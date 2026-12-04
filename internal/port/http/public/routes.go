package public

// Маршруты API.
const (
	pathRegister    = "/api/user/register"
	pathLogin       = "/api/user/login"
	pathOrders      = "/api/user/orders"
	pathBalance     = "/api/user/balance"
	pathWithdraw    = "/api/user/balance/withdraw"
	pathWithdrawals = "/api/user/withdrawals"
)

// Заголовки и типы содержимого.
const (
	headerContentType = "Content-Type"
	mediaTypeJSON     = "application/json"
	mediaTypeText     = "text/plain"
)
