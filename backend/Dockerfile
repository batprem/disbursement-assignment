FROM golang:1.25-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum* ./backend/
WORKDIR /src/backend
RUN go mod download
WORKDIR /src
COPY backend/ ./backend/
COPY frontend/ ./frontend/
WORKDIR /src/backend
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

FROM alpine:3.20
RUN adduser -D -H app
COPY --from=build /out/server /usr/local/bin/server
# Templates, static assets, and locale catalogs are read from disk at runtime.
COPY frontend/ /srv/frontend/
ENV FRONTEND_DIR=/srv/frontend
USER app
EXPOSE 8080
ENTRYPOINT ["server"]
