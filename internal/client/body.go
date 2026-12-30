/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/ArvinZJC/ctyun-cli/internal/apicontract"
	"github.com/ArvinZJC/ctyun-cli/internal/regularfile"
	"github.com/ArvinZJC/ctyun-cli/internal/staging"
)

// snapshotFile is the filesystem boundary for preparing an immutable upload.
// Its small interface lets failure tests exercise disk errors without filling a real disk.
type snapshotFile interface {
	io.WriteCloser
	Name() string
	Stat() (os.FileInfo, error)
}

// BodyInput contains resolved values for one explicit request encoder.
type BodyInput struct {
	MemberFields []string
	JSONFields   []string
	Encoding     string
	ContentType  string
	Fields       map[string]any
	Document     string
	Parts        []BodyPart
}

// BodyPart is a resolved multipart scalar or local file path.
type BodyPart struct {
	Name, Value, ContentType string
	File                     bool
}

// PreparedBody owns an immutable byte snapshot and its signing digest.
type PreparedBody struct {
	sensitiveValues []string
	Length          int64
	SHA256          string
	ContentType     string
	data            []byte
	file            *os.File
	mu              sync.Mutex
	readers         int
	closed          bool
}

// snapshotReader has its own offset on the verified upload file. The transport
// may still be using it when the command releases its prepared body.
type snapshotReader struct {
	*io.SectionReader
	body   *PreparedBody
	closed bool
}

// Close releases this reader's share of the file exactly once.
func (reader *snapshotReader) Close() error {
	body := reader.body
	body.mu.Lock()
	defer body.mu.Unlock()
	if reader.closed {
		return nil
	}
	reader.closed = true
	body.readers--
	if body.closed && body.readers == 0 {
		return body.file.Close()
	}
	return nil
}

// Open starts an independent reader at the beginning of the prepared snapshot.
func (body *PreparedBody) Open() (io.ReadCloser, error) {
	body.mu.Lock()
	defer body.mu.Unlock()
	if body.closed {
		return nil, apicontract.Invalid("request.closed")
	}
	if body.file != nil {
		body.readers++
		return &snapshotReader{SectionReader: io.NewSectionReader(body.file, 0, body.Length), body: body}, nil
	}
	return io.NopCloser(bytes.NewReader(body.data)), nil
}

// Close retires the snapshot without interrupting readers still owned by the transport.
func (body *PreparedBody) Close() error {
	body.mu.Lock()
	defer body.mu.Unlock()
	if body.closed {
		return nil
	}
	body.closed = true
	if body.file != nil && body.readers == 0 {
		return body.file.Close()
	}
	return nil
}

// PrepareBody serialises once and retires the temporary name before the first
// request. All attempts read the same snapshot, even if the name is reused.
func PrepareBody(input BodyInput) (*PreparedBody, error) {
	if input.Encoding != "file" && input.Encoding != "multipart" {
		return encodeBody(input, nil)
	}
	var body *PreparedBody
	err := staging.WithFile(os.TempDir()+string(os.PathSeparator), "ctyun-body-", func(file staging.File) error {
		var err error
		body, err = encodeBody(input, file.File)
		return err
	})
	return body, err
}

// encodeBody hashes the bytes sent to the memory buffer or private staging file.
// The caller owns cleanup of the staging file on failure.
func encodeBody(input BodyInput, file snapshotFile) (_ *PreparedBody, err error) {
	body := &PreparedBody{ContentType: input.ContentType}
	var buffer bytes.Buffer
	var destination io.Writer = &buffer
	if file != nil {
		destination = file
	}
	hash := sha256.New()
	writer := io.MultiWriter(destination, hash)
	switch input.Encoding {
	case "json":
		if body.ContentType == "" {
			body.ContentType = "application/json"
		}
		if len(input.Fields) != 0 {
			var data []byte
			data, err = json.Marshal(input.Fields)
			if err == nil {
				_, err = writer.Write(data)
			}
		}
	case "xml":
		if body.ContentType == "" {
			body.ContentType = "application/xml"
		}
		if _, err = DecodeXML([]byte(input.Document)); err == nil {
			_, err = io.WriteString(writer, input.Document)
		}
	case "form":
		if body.ContentType == "" {
			body.ContentType = "application/x-www-form-urlencoded"
		}
		values := url.Values{}
		for key, value := range input.Fields {
			if slices.Contains(input.MemberFields, key) {
				if err := encodeFormMembers(values, input.Fields, key, value); err != nil {
					return nil, err
				}
				continue
			}
			if slices.Contains(input.JSONFields, key) {
				encoded, encodeErr := json.Marshal(value)
				if encodeErr != nil {
					return nil, encodeErr
				}
				values.Set(key, string(encoded))
				continue
			}
			switch value.(type) {
			case string, bool, json.Number:
				values.Set(key, fmt.Sprint(value))
			default:
				return nil, apicontract.Invalid("request.form")
			}
		}
		_, err = io.WriteString(writer, values.Encode())
	case "file":
		if body.ContentType == "" {
			body.ContentType = "application/octet-stream"
		}
		err = copyBodyFile(writer, input.Document)
	case "multipart":
		multipartWriter := multipart.NewWriter(writer)
		body.ContentType = multipartWriter.FormDataContentType()
		seen := apicontract.MultipartNames{}
		for _, part := range input.Parts {
			if err := seen.Add(part.Name); err != nil {
				return nil, err
			}
			if !part.File && sensitiveFieldName.MatchString(part.Name) {
				body.sensitiveValues = append(body.sensitiveValues, part.Value)
			}
			params := map[string]string{"name": part.Name}
			if part.File {
				params["filename"] = filepath.Base(part.Value)
			}
			header := textproto.MIMEHeader{"Content-Disposition": {mime.FormatMediaType("form-data", params)}}
			if part.ContentType != "" {
				if !apicontract.MediaTypeHeader(part.ContentType) {
					return nil, apicontract.Invalid("request.parts.content_type")
				}
				header.Set("Content-Type", part.ContentType)
			} else if part.File {
				header.Set("Content-Type", "application/octet-stream")
			}
			var field io.Writer
			field, err = multipartWriter.CreatePart(header)
			if err != nil {
				return nil, err
			}
			if part.File {
				err = copyBodyFile(field, part.Value)
			} else {
				_, err = io.WriteString(field, part.Value)
			}
			if err != nil {
				return nil, err
			}
		}
		err = multipartWriter.Close()
	default:
		return nil, apicontract.Invalid("request.encoding")
	}
	if err != nil {
		return nil, err
	}
	body.SHA256 = hex.EncodeToString(hash.Sum(nil))
	if file != nil {
		var info os.FileInfo
		info, err = file.Stat()
		if err != nil {
			return nil, err
		}
		body.Length = info.Size()
		if err = file.Close(); err != nil {
			return nil, err
		}
		body.file, err = openSnapshotReader(file.Name())
		if err != nil {
			return nil, err
		}
		opened, statErr := body.file.Stat()
		if statErr != nil || !os.SameFile(info, opened) || opened.Size() != body.Length {
			return nil, errors.Join(apicontract.Invalid("request.file"), statErr, body.file.Close())
		}
	} else {
		body.data = buffer.Bytes()
		body.Length = int64(len(body.data))
	}
	return body, nil
}

// copyBodyFile accepts only regular files and closes them after snapshot creation.
func copyBodyFile(destination io.Writer, path string) error {
	file, err := OpenRegularFile(path)
	if err != nil {
		return err
	}
	// The source is read-only; io.Copy reports payload read or write failures.
	defer func() { _ = file.Close() }()
	_, err = io.Copy(destination, file)
	return err
}

// OpenRegularFile reports special inputs as request file errors.
func OpenRegularFile(path string) (*os.File, error) {
	file, _, err := regularfile.Open(path)
	if errors.Is(err, regularfile.ErrNotRegular) {
		return nil, apicontract.Invalid("request.file")
	}
	return file, err
}
