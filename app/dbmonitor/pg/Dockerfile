FROM postgres:16-alpine AS build
RUN apk add --no-cache gcc musl-dev
COPY monitor.c .
RUN gcc -Wall -Werror -O2 -fPIC -shared -I$(pg_config --includedir-server) monitor.c -o /monitor.so
FROM postgres:16-alpine
COPY --from=build /monitor.so /usr/local/lib/postgresql/monitor.so
