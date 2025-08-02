# PyAirtable User Service

A comprehensive Go microservice for user management, built with Fiber v2 and designed for scalability, performance, and maintainability.

## Overview

The PyAirtable User Service provides complete user lifecycle management with advanced features including user profiles, preferences, activity tracking, avatar management, and powerful search capabilities. Built with modern Go practices and cloud-native deployment in mind.

## Features

### Core User Management
- **Complete CRUD Operations**: Create, read, update, and delete users with validation
- **User Profiles**: Extended profile information with custom fields and social links
- **User Preferences**: Application settings and user preferences management
- **Activity Tracking**: Comprehensive user activity logging and audit trails
- **Avatar Management**: S3-based avatar upload and management
- **Advanced Search**: Full-text search across user data with filtering and pagination
- **Tenant Support**: Multi-tenant architecture with tenant isolation

### Technical Features
- **High Performance**: Built with Fiber v2 for fast HTTP handling
- **Database Integration**: PostgreSQL with GORM ORM and optimized queries
- **Caching**: Redis caching for user data and session management
- **Authentication Integration**: Auth service integration for permission validation
- **Event Publishing**: Event-driven architecture for user lifecycle events
- **S3 Integration**: AWS S3 for avatar and file storage
- **Monitoring**: Prometheus metrics and comprehensive health checks
- **Logging**: Structured logging with activity tracking
- **Container Ready**: Docker multi-stage builds optimized for production
- **Kubernetes Native**: Complete K8s manifests with HPA and ingress
- **Comprehensive Testing**: Unit and integration tests with high coverage

## Quick Start

### Prerequisites

- Go 1.21+
- Docker & Docker Compose
- PostgreSQL 15+
- Redis 7+

### Local Development

1. **Clone and setup**:
   ```bash
   git clone <repository-url>
   cd pyairtable-user-service-go
   cp .env.example .env
   ```

2. **Start dependencies**:
   ```bash
   make dev
   ```

3. **Run the service**:
   ```bash
   make run
   ```

The service will be available at `http://localhost:8002`

### Using Docker

```bash
# Build and run with Docker Compose
make docker-compose-up

# Or build and run individually
make docker-build
make docker-run
```

## API Endpoints

### System Endpoints
| Method | Endpoint | Description | Auth Required |
|--------|----------|-------------|---------------|
| GET | `/health` | Health check | No |
| GET | `/metrics` | Prometheus metrics | No |

### User Management
| Method | Endpoint | Description | Auth Required |
|--------|----------|-------------|---------------|
| POST | `/api/v1/users` | Create user | Optional |
| GET | `/api/v1/users` | List users (paginated) | Optional |
| GET | `/api/v1/users/:id` | Get user by ID | Optional |
| PUT | `/api/v1/users/:id` | Update user | Optional |
| DELETE | `/api/v1/users/:id` | Delete user (soft delete) | Optional |
| GET | `/api/v1/users/search` | Search users | Optional |
| GET | `/api/v1/users/stats` | Get user statistics | Optional |

### User Profile Management
| Method | Endpoint | Description | Auth Required |
|--------|----------|-------------|---------------|
| GET | `/api/v1/users/:id/profile` | Get user profile | Optional |
| PUT | `/api/v1/users/:id/profile` | Update user profile | Optional |

### User Preferences
| Method | Endpoint | Description | Auth Required |
|--------|----------|-------------|---------------|
| GET | `/api/v1/users/:id/preferences` | Get user preferences | Optional |
| PUT | `/api/v1/users/:id/preferences` | Update user preferences | Optional |

### Avatar Management
| Method | Endpoint | Description | Auth Required |
|--------|----------|-------------|---------------|
| POST | `/api/v1/users/:id/avatar` | Upload user avatar | Optional |
| DELETE | `/api/v1/users/:id/avatar` | Delete user avatar | Optional |

### Activity Tracking
| Method | Endpoint | Description | Auth Required |
|--------|----------|-------------|---------------|
| GET | `/api/v1/users/:id/activities` | Get user activities | Optional |

### Example API Usage

```bash
# Create a new user
curl -X POST http://localhost:8002/api/v1/users \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@example.com",
    "first_name": "John",
    "last_name": "Doe",
    "tenant_id": 1
  }'

# Get user by ID
curl http://localhost:8002/api/v1/users/1

# Search users
curl "http://localhost:8002/api/v1/users/search?q=john&tenant_id=1&limit=10"

# Upload avatar
curl -X POST http://localhost:8002/api/v1/users/1/avatar \
  -F "avatar=@/path/to/image.jpg"

# Update user profile
curl -X PUT http://localhost:8002/api/v1/users/1/profile \
  -H "Content-Type: application/json" \
  -d '{
    "bio": "Software developer",
    "company": "Tech Corp",
    "location": "San Francisco"
  }'
```

## Configuration

Configuration is managed through environment variables:

### Core Configuration
| Variable | Description | Default |
|----------|-------------|---------|
| `PORT` | Server port | 8002 |
| `HOST` | Server host | 0.0.0.0 |
| `LOG_LEVEL` | Logging level | info |

### Database Configuration
| Variable | Description | Default |
|----------|-------------|---------|
| `DB_HOST` | Database host | localhost |
| `DB_PORT` | Database port | 5432 |
| `DB_USER` | Database user | postgres |
| `DB_PASSWORD` | Database password | postgres |
| `DB_NAME` | Database name | pyairtable_users |
| `DB_SSL_MODE` | SSL mode | disable |

### Redis Configuration
| Variable | Description | Default |
|----------|-------------|---------|
| `REDIS_HOST` | Redis host | localhost |
| `REDIS_PORT` | Redis port | 6379 |
| `REDIS_PASSWORD` | Redis password | (empty) |
| `REDIS_DB` | Redis database | 0 |

### Authentication Configuration
| Variable | Description | Default |
|----------|-------------|---------|
| `JWT_SECRET` | JWT signing secret | your-secret-key |
| `JWT_TTL` | JWT token TTL (seconds) | 3600 |
| `AUTH_SERVICE_URL` | Auth service URL | http://localhost:8001 |
| `AUTH_API_KEY` | Auth service API key | (empty) |

### AWS S3 Configuration
| Variable | Description | Default |
|----------|-------------|---------|
| `S3_REGION` | AWS S3 region | us-east-1 |
| `S3_AVATAR_BUCKET` | S3 bucket for avatars | pyairtable-user-avatars |
| `AWS_ACCESS_KEY_ID` | AWS access key | (empty) |
| `AWS_SECRET_ACCESS_KEY` | AWS secret key | (empty) |

### CORS Configuration
| Variable | Description | Default |
|----------|-------------|---------|
| `CORS_ALLOWED_ORIGINS` | Allowed CORS origins | * |

See `.env.example` for a complete list.

## Development

### Available Commands

```bash
make help          # Show all available commands
make deps          # Download dependencies
make build         # Build the application
make run           # Run the application
make test          # Run tests
make test-coverage # Run tests with coverage
make bench         # Run benchmarks
make lint          # Run linter
make format        # Format code
make clean         # Clean build artifacts
```

### Project Structure

```
service_name=userservice/
├── cmd/SERVICE_NAME=user-service/           # Application entrypoint
├── internal/                      # Private application code
│   ├── config/                   # Configuration management
│   ├── handlers/                 # HTTP handlers
│   ├── services/                 # Business logic
│   ├── repositories/             # Data access layer
│   ├── middleware/               # Custom middleware
│   └── models/                   # Data models
├── pkg/                          # Public packages
│   ├── database/                 # Database utilities
│   ├── redis/                    # Redis utilities
│   ├── logger/                   # Logging utilities
│   └── metrics/                  # Metrics utilities
├── test/                         # Test files
├── deployments/                  # Deployment configs
│   ├── docker/                   # Docker configs
│   └── k8s/                      # Kubernetes manifests
└── .github/workflows/            # CI/CD workflows
```

### Testing

```bash
# Run all tests
make test

# Run with coverage
make test-coverage

# Run only unit tests
go test ./test/unit/...

# Run only integration tests
go test ./test/integration/...

# Run benchmarks
make bench
```

### Adding New Features

1. **Add models** in `internal/models/`
2. **Create repositories** in `internal/repositories/`
3. **Implement services** in `internal/services/`
4. **Add handlers** in `internal/handlers/`
5. **Register routes** in `cmd/SERVICE_NAME=user-service/main.go`
6. **Add tests** in `test/unit/` and `test/integration/`

## Deployment

### Docker

```bash
# Build image
make docker-build

# Run container
make docker-run
```

### Kubernetes

```bash
# Deploy to Kubernetes
kubectl apply -k deployments/k8s/

# Check deployment status
kubectl get pods -n service_name=userservice
```

### Environment-specific Deployments

The service includes Kustomize configurations for different environments:

- **Development**: Basic setup with minimal resources
- **Staging**: Production-like setup with monitoring
- **Production**: Full setup with HPA, ingress, and security policies

## Monitoring

### Health Checks

- **Liveness**: `GET /health`
- **Readiness**: `GET /health` (customize as needed)

### Metrics

Prometheus metrics are available at `/metrics`:

- HTTP request metrics (count, duration)
- Database connection metrics
- Redis connection metrics
- Custom business metrics

### Logging

Structured JSON logging with configurable levels:

```json
{
  "time": "2024-01-01T12:00:00Z",
  "level": "INFO",
  "msg": "Server started",
  "port": "SERVICE_PORT=8002"
}
```

## Security

- **JWT Authentication**: Secure token-based auth
- **CORS**: Configurable cross-origin policies
- **Rate Limiting**: Built-in request rate limiting
- **Security Headers**: Helmet middleware for security headers
- **Input Validation**: Request validation and sanitization

## Contributing

1. Fork the repository
2. Create a feature branch: `git checkout -b feature/amazing-feature`
3. Commit changes: `git commit -m 'Add amazing feature'`
4. Push to branch: `git push origin feature/amazing-feature`
5. Open a Pull Request

### Code Standards

- Follow Go best practices and conventions
- Write tests for new features
- Update documentation as needed
- Run linter and formatter before submitting

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## Support

For support and questions:

- **Author**: AUTHOR_NAME='PyAirtable Team'
- **Issues**: [GitHub Issues](https://github.com/yourorg/SERVICE_NAME=user-service/issues)
- **Documentation**: [Wiki](https://github.com/yourorg/SERVICE_NAME=user-service/wiki)

---

Generated with [Go Microservice Template](https://github.com/yourorg/go-microservice-template)