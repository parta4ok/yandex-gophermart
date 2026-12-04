package middleware

import (
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
)

const (
	headerAcceptEncoding  = "Accept-Encoding"
	headerContentEncoding = "Content-Encoding"
	headerContentLength   = "Content-Length"
	headerContentType     = "Content-Type"
	headerVary            = "Vary"
	encodingGzip          = "gzip"
)

// Compression распаковывает тела запросов, сжатые gzip, и сжимает непустые
// ответы клиентам, принимающим gzip.
type Compression struct {
	log logger.Logger
}

// NewCompression создаёт обработчик сжатия. Возвращает ошибку ErrInvalidParam,
// если логгер не задан.
func NewCompression(log logger.Logger) (*Compression, error) {
	if log == nil {
		return nil, errors.Wrap(ErrInvalidParam, "new compression: logger is nil")
	}

	return &Compression{log: log}, nil
}

// Handler оборачивает next сжатием. На тело с неверным заголовком gzip отвечает
// статусом 400; повреждение дальше по телу обнаруживается при его чтении.
func (c *Compression) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		if strings.EqualFold(req.Header.Get(headerContentEncoding), encodingGzip) {
			reader, err := gzip.NewReader(req.Body)
			if err != nil {
				http.Error(resp, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)

				return
			}

			req.Body = reader
			req.Header.Del(headerContentEncoding)
			req.ContentLength = -1
		}

		resp.Header().Add(headerVary, headerAcceptEncoding)

		if !c.accepted(req.Header.Get(headerAcceptEncoding)) {
			next.ServeHTTP(resp, req)

			return
		}

		compressed := &gzipResponse{ResponseWriter: resp}

		next.ServeHTTP(compressed, req)

		if err := compressed.close(); err != nil {
			c.log.Warn("compress response", "error", err.Error())
		}
	})
}

// accepted сообщает, принимает ли клиент ответы gzip согласно заголовку
// Accept-Encoding.
func (c *Compression) accepted(header string) bool {
	for item := range strings.SplitSeq(header, ",") {
		coding, parameters, _ := strings.Cut(item, ";")
		if !strings.EqualFold(strings.TrimSpace(coding), encodingGzip) {
			continue
		}

		weight, found := strings.CutPrefix(strings.TrimSpace(parameters), "q=")
		if !found {
			return true
		}

		quality, err := strconv.ParseFloat(weight, 64)

		return err == nil && quality > 0
	}

	return false
}

// gzipResponse сжимает тело ответа. Статус отправляется вместе с первой частью
// тела: только тогда известно, что ответ не пуст.
type gzipResponse struct {
	http.ResponseWriter

	status int
	writer *gzip.Writer
}

// WriteHeader запоминает статус ответа.
func (r *gzipResponse) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}

// Write сжимает и отправляет часть тела ответа.
func (r *gzipResponse) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}

	if r.writer == nil {
		header := r.Header()
		if header.Get(headerContentType) == "" {
			header.Set(headerContentType, http.DetectContentType(data))
		}

		header.Set(headerContentEncoding, encodingGzip)
		header.Del(headerContentLength)
		r.sendStatus()
		r.writer = gzip.NewWriter(r.ResponseWriter)
	}

	return r.writer.Write(data)
}

// close завершает сжатый поток, а для пустого ответа отправляет только статус.
func (r *gzipResponse) close() error {
	if r.writer == nil {
		r.sendStatus()

		return nil
	}

	if err := r.writer.Close(); err != nil {
		return errors.Wrap(err, "close gzip stream")
	}

	return nil
}

// sendStatus отправляет запомненный статус.
func (r *gzipResponse) sendStatus() {
	if r.status == 0 {
		r.status = http.StatusOK
	}

	r.ResponseWriter.WriteHeader(r.status)
}
