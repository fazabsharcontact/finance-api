# Finance API

REST API pencatat keuangan pribadi berbasis **Go**, **PostgreSQL** (`pgx/v5`), dan **JWT** (`jwt-go`) dengan hashing password menggunakan **bcrypt**. Mendukung autentikasi pengguna, manajemen transaksi (pembuatan, filter, penghapusan), serta ringkasan keuangan (`GET /summary`).

## Tech Stack

- **Language:** Go
- **Database:** PostgreSQL (`github.com/jackc/pgx/v5`)
- **Authentication:** JWT (`github.com/golang-jwt/jwt` / `jwt-go`) & `bcrypt`
- **API Testing:** Postman

## Struktur Proyek

```text
finance-api/
├── cmd/
│   └── api/
│       └── main.go              # Entry point & registrasi route
├── internal/
│   ├── handler/                 # HTTP handler (auth, transactions, summary)
│   ├── middleware/              # JWT auth middleware & context helper
│   └── model/                   # Struct request & response
├── .env.example                 # Contoh variabel lingkungan
├── go.mod
└── README.md