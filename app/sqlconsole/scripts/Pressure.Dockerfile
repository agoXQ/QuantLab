# Context: app/sqlconsole, never the repository root or its credentials.
FROM golang:1.25-bookworm@sha256:3b4a11519ad929d1e1d261a12cff056f0c85b735253d7d861346b9c6f8b36437 AS build
ENV GOWORK=off CGO_ENABLED=1 GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY internal/ internal/
COPY migrations/ migrations/
RUN --network=none --mount=type=cache,id=quantlab-sql-linux,target=/root/.cache/go-build go test -c -trimpath -mod=readonly -tags netgo,osusergo \
    -ldflags="-s -w -linkmode external -extldflags -static" -o /pressure.test ./internal/console

FROM scratch
COPY --from=build /pressure.test /pressure.test
COPY --from=build /src/migrations/ /lab/migrations/
WORKDIR /lab/internal/console
USER 10003:10010
ENTRYPOINT ["/pressure.test"]
