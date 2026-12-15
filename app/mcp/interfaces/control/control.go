// Package control serves only the private mutually authenticated Gateway channel.
package control

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"github.com/agoXQ/QuantLab/app/mcp/domain/page"
	"net"
	"os"
	"time"

	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/app/mcp/pb"
	"github.com/lib/pq"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

type Service struct {
	pb.UnimplementedMCPControlServer
	Store                 oauth.Store
	StopGrants, StopSaves bool
}

var unavailable = status.Error(codes.Unavailable, "control temporarily unavailable")
var missing = status.Error(codes.NotFound, "request unavailable")

func (s *Service) GetConsent(_ context.Context, in *pb.Subject) (*pb.Consent, error) {
	c, e := s.Store.Bind(in.Id, in.Owner)
	if e != nil {
		return nil, missing
	}
	return &pb.Consent{ClientId: c.Client, RedirectUri: c.Callback, Scopes: c.Scopes, ExpiresAt: c.Expires.UTC().Format(time.RFC3339), AccountHint: fmt.Sprintf("***%02d", in.Owner%100)}, nil
}
func (s *Service) DecideConsent(_ context.Context, in *pb.Decision) (*pb.Redirect, error) {
	if in.Subject == nil {
		return nil, missing
	}
	if in.Approve && s.StopGrants {
		return nil, unavailable
	}
	location, e := s.Store.Decide(in.Subject.Id, in.Subject.Owner, oauth.Decision{Approve: in.Approve, Scopes: in.Scopes, Minutes: int(in.Minutes), Tasks: int(in.Tasks), ConfirmationVersion: in.ConfirmationVersion})
	if e != nil {
		return nil, missing
	}
	return &pb.Redirect{RedirectUri: location}, nil
}
func (s *Service) ListGrants(ctx context.Context, in *pb.Subject) (*pb.Grants, error) {
	rows, e := s.Store.DB.QueryContext(ctx, `SELECT g.id,g.client_id,g.scopes,g.expires_at,g.revoked_at IS NOT NULL,l.task_limit,
 (SELECT max(occurred_at) FROM mcp.audit_events a WHERE a.owner_id=g.owner_id AND a.resource=g.resource AND a.client_id=g.client_id AND a.action NOT LIKE 'grant.%')
 FROM mcp.grants g JOIN mcp.authorization_limits l ON g.id=l.grant_id
 WHERE g.owner_id=$1 AND g.resource=$2 ORDER BY g.expires_at DESC,g.id`, in.Owner, s.Store.Resource)
	if e != nil {
		return nil, unavailable
	}
	defer rows.Close()
	out := new(pb.Grants)
	for rows.Next() {
		row := new(pb.Grant)
		var expires time.Time
		var last sql.NullTime
		if e = rows.Scan(&row.GrantId, &row.ClientId, pq.Array(&row.Scopes), &expires, &row.Revoked, &row.TaskLimit, &last); e != nil {
			return nil, unavailable
		}
		if last.Valid {
			row.LastUsedAt = last.Time.UTC().Format(time.RFC3339)
		}
		row.ExpiresAt = expires.UTC().Format(time.RFC3339)
		out.Items = append(out.Items, row)
	}
	if rows.Err() != nil {
		return nil, unavailable
	}
	return out, nil
}
func (s *Service) RevokeGrant(ctx context.Context, in *pb.Subject) (*pb.Revocation, error) {
	res, e := s.Store.DB.ExecContext(ctx, "UPDATE mcp.grants SET revoked_at=COALESCE(revoked_at,now()) WHERE id=$1 AND owner_id=$2 AND resource=$3", in.Id, in.Owner, s.Store.Resource)
	if e != nil {
		return nil, missing
	}
	n, e := res.RowsAffected()
	if e != nil || n != 1 {
		return nil, missing
	}
	return &pb.Revocation{Revoked: true}, nil
}

func Credentials(server bool) (credentials.TransportCredentials, error) {
	return TLSCredentials(server, "quantlab-mcp.internal")
}
func TLSCredentials(server bool, host string) (credentials.TransportCredentials, error) {
	cert, e := tls.LoadX509KeyPair(os.Getenv("MCP_CONTROL_CERT"), os.Getenv("MCP_CONTROL_KEY"))
	if e != nil {
		return nil, e
	}
	b, e := os.ReadFile(os.Getenv("MCP_CONTROL_CA"))
	if e != nil {
		return nil, e
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(b) {
		return nil, errors.New("invalid control CA")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}}
	if server {
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
		cfg.ClientCAs = roots
		cfg.VerifyConnection = func(c tls.ConnectionState) error {
			return c.PeerCertificates[0].VerifyHostname("quantlab-gateway.internal")
		}
	} else {
		cfg.RootCAs = roots
		cfg.ServerName = host
	}
	return credentials.NewTLS(cfg), nil
}
func Serve(addr string, service *Service) error {
	creds, e := Credentials(true)
	if e != nil {
		return e
	}
	listener, e := net.Listen("tcp", addr)
	if e != nil {
		return e
	}
	server := grpc.NewServer(grpc.Creds(creds))
	pb.RegisterMCPControlServer(server, service)
	return server.Serve(listener)
}
func (s *Service) ListAudit(ctx context.Context, in *pb.AuditQuery) (*pb.AuditPage, error) {
	rows, next, e := s.Store.History(ctx, in.Owner, in.Filter, in.Cursor, int(in.Limit))
	if errors.Is(e, page.Invalid) {
		return nil, status.Error(codes.InvalidArgument, "invalid page")
	}
	if e != nil {
		return nil, unavailable
	}
	out := &pb.AuditPage{NextCursor: next, HasMore: next != ""}
	for _, v := range rows {
		out.Items = append(out.Items, &pb.AuditEntry{RequestId: v.Request, ClientId: v.Client, Action: v.Action, Outcome: v.Outcome, OccurredAt: v.At.UTC().Format(time.RFC3339), UsageDelta: v.Delta})
	}
	return out, nil
}
