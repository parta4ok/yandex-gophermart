package middleware

// Способы передачи токена аутентификации.
const (
	// HeaderAuthorization — заголовок с токеном.
	HeaderAuthorization = "Authorization"
	// BearerPrefix предшествует токену в заголовке HeaderAuthorization.
	BearerPrefix = "Bearer "
	// TokenCookieName — имя cookie с токеном.
	TokenCookieName = "token"
)
