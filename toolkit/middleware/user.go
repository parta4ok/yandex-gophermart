package middleware

import "context"

// userKey — ключ идентификатора пользователя в контексте.
type userKey struct{}

// NewUserContext возвращает контекст запроса, выполняемого от имени
// пользователя userID.
func NewUserContext(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, userKey{}, userID)
}

// Users читает пользователя из контекста запроса.
type Users struct{}

// NewUsers создаёт читателя пользователя из контекста.
func NewUsers() Users {
	return Users{}
}

// ID возвращает идентификатор пользователя, от имени которого выполняется
// запрос. Второе значение равно false, если пользователь не определён.
func (Users) ID(ctx context.Context) (int64, bool) {
	userID, found := ctx.Value(userKey{}).(int64)

	return userID, found
}
