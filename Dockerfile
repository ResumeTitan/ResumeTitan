# syntax=docker/dockerfile:1

# ---- build stage -----------------------------------------------------------
FROM golang:1.27 AS build

WORKDIR /src

# Cache dependency downloads. go.sum appears once dependencies are added.
COPY go.* ./
RUN go mod download

COPY . .

# Static binary: CGO is off, so there is no libc dependency and it runs on a
# distroless base. The frontend is embedded via go:embed, so nothing else is
# needed at runtime.
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/server \
    ./cmd/server

# ---- runtime stage ---------------------------------------------------------
# Distroless static: no shell, no package manager, but CA certificates are
# included so outbound HTTPS (the LLM, SMTP) will work. Runs as root so the
# attached Fly volume at /data is writable; switch to the :nonroot tag once the
# volume's ownership is handled.
FROM gcr.io/distroless/static-debian12

COPY --from=build /out/server /server

# The app binds 0.0.0.0 and reads PORT (default 8080).
EXPOSE 8080

ENTRYPOINT ["/server"]
