package access

import "context"

type Principal struct {
	ID   int64
	Role string
}
type key struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, key{}, p)
}
func FromContext(ctx context.Context) Principal { p, _ := ctx.Value(key{}).(Principal); return p }

// SalesScope nol berarti akses lintas sales milik admin/pemilik; dipanggil setelah middleware autentikasi.
func SalesScope(ctx context.Context) int64 {
	p := FromContext(ctx)
	if p.Role == "sales" {
		return p.ID
	}
	return 0
}
