# Northwind API

A RESTful API for the classic Northwind database, built with Go and [Gin](https://github.com/gin-gonic/gin). This project demonstrates clean architecture, modular design, JWT authentication, and structured logging using [zerolog](https://github.com/rs/zerolog).

## Features

- Customer and Employee endpoints (CRUD)
- JWT-based authentication (middleware)
- Swagger/OpenAPI documentation (docs/swagger.yaml)
- Structured logging with zerolog
- Environment-based configuration
- Graceful shutdown
- PostgreSQL untuk API dan SQLite sebagai sumber arsip Northwind

## Project Structure

```
.
├── main.go
├── go.mod
├── internal/
│   ├── config/         # App config & DB setup
│   ├── handlers/       # HTTP handlers
│   ├── logging/        # Logger setup & middleware
│   ├── middleware/     # Custom Gin middleware
│   ├── models/         # Data models & responses
│   ├── repositories/   # Data access layer
│   ├── routes/         # Route registration
│   ├── server/         # Gin engine setup
│   └── utils/          # Utilities (e.g., JWT)
├── docs/               # Swagger docs
├── .env                # Environment variables
├── .air.toml           # Live reload config
└── tmp/                # Build artifacts
```

## Getting Started

### Prerequisites

- Go 1.25+
- [swag](https://github.com/swaggo/swag) (for Swagger docs)
- PostgreSQL

### Setup

1. **Clone the repo:**
   ```sh
   git clone https://github.com/yourusername/northwind-api.git
   cd northwind-api
   ```

2. **Copy and edit [`.env`](.env ):**
   ```sh
   cp .env.example .env
   # Edit as needed (JWT_SECRET, PORT, etc.)
   ```

3. **Install dependencies:**
   ```sh
   go mod tidy
   ```

4. **Siapkan PostgreSQL development.** Isi `DB_PATH_NEON` pada environment API.
   Untuk menyalin data SQLite, ikuti [panduan migrasi Neon](docs/MIGRASI_NEON.md).
   Untuk memulai dengan skema kosong, jalankan `go run ./cmd/migrate` lalu
   `go run ./cmd/bootstrap-admin` dengan kredensial bootstrap melalui environment.

5. **Generate Swagger docs:**
   ```sh
   swag init -g main.go -o ./docs --exclude ./tmp
   ```

6. **Run the server:**
   ```sh
   go run main.go
   # or with live reload (requires air)
   air
   ```

## API Documentation

- Swagger UI: [http://localhost:8080/swagger/index.html](http://localhost:8080/swagger/index.html)
- Health check: `GET /healthz`
- Versioned API: `GET /api/v1/...`

## Configuration

See [`internal/config/config.go`](internal/config/config.go ) for config loading. Main environment variables:

- `JWT_SECRET` (required)
- `PORT` (default: 8080)
- `DB_PATH_NEON` (wajib, URL PostgreSQL)
- `BIND_HOST` (opsional, gunakan `127.0.0.1` untuk menjalankan API di localhost)
- `GO_ENV` (default: development)
- `API_VERSION` (default: v1)

## Logging

- Production logs use JSON on stdout. Development also writes to `app.log` when the file is writable.
- HTTP requests are logged via middleware ([`internal/logging/logger.go`](internal/logging/logger.go )).

## License

MIT

---

**See also:**  
- [`main.go`](main.go ) – Entry point  
- [`internal/routes/routes.go`](internal/routes/routes.go ) – Route registration  
- [`internal/config/config.go`](internal/config/config.go ) – Configuration  
- [`docs/swagger.yaml`](docs/swagger.yaml ) – OpenAPI spec
