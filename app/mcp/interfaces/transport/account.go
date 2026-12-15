package transport

import (
	"context"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	userpb "github.com/agoXQ/QuantLab/app/user/pb"
	"google.golang.org/grpc/metadata"
	"net/http"
	"strconv"
	"time"
)

func verifyAccount(ctx context.Context, client userpb.UserServiceClient, p oauth.Principal) (Access, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", strconv.FormatInt(p.Owner, 10)))
	res, err := client.GetUser(ctx, &userpb.GetUserRequest{UserId: p.Owner})
	if err != nil {
		return Access{}, err
	}
	u := res.GetUser()
	// Guide is available to every active account. Private data and compute
	// remain disabled until their own entitlement sources are connected.
	zero := 0
	return Access{Owner: p.Owner, Active: u.GetId() == p.Owner && u.GetStatus() == 1, Granted: p.Scopes, Entitled: []string{"research:guide"}, Remaining: &zero}, nil
}

type verifiedKey struct{}

func AccountAuth(store oauth.Store, client userpb.UserServiceClient) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return store.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := oauth.Current(r.Context())
			if !ok {
				w.WriteHeader(401)
				return
			}
			a, err := verifyAccount(r.Context(), client, p)
			if err != nil {
				w.WriteHeader(503)
				return
			}
			if !a.allows() {
				w.WriteHeader(403)
				return
			}
			a.Store = &store
			a.Principal = p
			a.Secret = store.Secret
			a.Middleware = audit(store, p)
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), verifiedKey{}, a)))
		}))
	}
}
