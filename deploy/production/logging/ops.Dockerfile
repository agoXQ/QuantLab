FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY app/ops ./app/ops
RUN CGO_ENABLED=0 go build -trimpath -o /query ./app/ops/cmd
FROM scratch
COPY --from=build /query /query
ENTRYPOINT ["/query"]
