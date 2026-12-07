# Nothing is compiled here: build bin/callmeback first (`make build`, CGO off, with
# GOOS/GOARCH for the target). Compiling inside Docker is very slow; the CI
# runner is much faster.
FROM alpine:3 AS certs

FROM scratch
WORKDIR /app
# for TLS connections to Supabase and to forwarded URLs
COPY --from=certs /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY ./bin/callmeback ./bin/callmeback
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/app/bin/callmeback"]
