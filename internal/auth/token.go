package auth

const tokenAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// NewToken returns n random alphanumeric characters.
func NewToken(n int) (string, error) {
	return randomString(n, tokenAlphabet)
}
