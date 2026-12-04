package middleware

import "net/http"

// recorder запоминает статус и размер ответа.
type recorder struct {
	http.ResponseWriter

	status int
	size   int
}

// WriteHeader запоминает и отправляет статус ответа.
func (r *recorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}

	r.ResponseWriter.WriteHeader(status)
}

// Write отправляет часть тела ответа и учитывает её размер.
func (r *recorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}

	written, err := r.ResponseWriter.Write(data)
	r.size += written

	return written, err
}

// Unwrap открывает исходный http.ResponseWriter для http.ResponseController.
func (r *recorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
