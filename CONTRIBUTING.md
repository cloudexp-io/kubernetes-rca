# Contributing to Kubernetes RCA

Thank you for your interest in contributing to Kubernetes RCA! This document provides guidelines and instructions for contributing to the project.

## Code of Conduct

This project adheres to a Code of Conduct that all contributors are expected to follow. Please read [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) before contributing.

## How to Contribute

### Reporting Issues

Before creating an issue, please:
1. Check if the issue already exists
2. Search the documentation and existing issues
3. Provide as much context as possible

When creating an issue, include:
- Clear description of the problem
- Steps to reproduce
- Expected vs actual behavior
- Environment details (Kubernetes version, OS, etc.)
- Relevant logs or error messages

### Suggesting Enhancements

Enhancement suggestions are welcome! Please:
1. Check if a similar enhancement has been proposed
2. Clearly describe the use case and benefits
3. Consider backward compatibility
4. Discuss in an issue before implementing large changes

### Contributing Code

#### Development Setup

1. **Fork and clone the repository**
   ```bash
   git clone https://github.com/cloudexp-io/kubernetes-rca.git
   cd kubernetes-rca
   ```

2. **Set up your development environment**
   - Go 1.25 or later
   - kubectl configured to access a test cluster
   - Docker (for building images)

3. **Create a branch**
   ```bash
   git checkout -b feature/your-feature-name
   # or
   git checkout -b fix/your-bug-fix
   ```

#### Development Guidelines

- Follow the [Coding Guidelines](docs/public/CODING_GUIDELINES.md)
- Write tests for new features and bug fixes
- Ensure all tests pass: `make test`
- Run linters: `make lint`
- Format code: `make fmt`

#### Commit Messages

We use [Conventional Commits](https://www.conventionalcommits.org/) for versioning:

- `feat:` - New feature
- `fix:` - Bug fix
- `docs:` - Documentation changes
- `refactor:` - Code refactoring
- `test:` - Test additions/changes
- `chore:` - Maintenance tasks

Examples:
```
feat: add support for custom evidence collectors
fix: resolve memory leak in event collector
docs: update quickstart guide
```

#### Pull Request Process

1. **Update documentation** if your changes affect user-facing behavior
2. **Add tests** for new functionality
3. **Ensure CI passes** - all checks must be green
4. **Update CHANGELOG.md** (if applicable) with your changes
5. **Request review** from maintainers

PR Checklist:
- [ ] Code follows project style guidelines
- [ ] Tests added/updated and passing
- [ ] Documentation updated
- [ ] Commit messages follow conventional commits
- [ ] No merge conflicts with main branch

### Testing

- Run unit tests: `go test ./...`
- Run specific package tests: `go test ./internal/worker`
- Run with coverage: `go test ./... -coverprofile=coverage.out`

### Documentation

- Update relevant documentation in `docs/public/`
- Keep README.md up to date
- Add code comments for public APIs
- Update examples if behavior changes

## Project Structure

- `cmd/` - Main application binaries (controller, worker)
- `api/` - Kubernetes API types (CRDs)
- `internal/` - Internal packages (not for external use)
- `deploy/` - Kubernetes manifests
- `docs/` - Documentation
- `examples/` - Example configurations

## Questions?

- Open a discussion in GitHub Discussions
- Check existing issues and documentation
- Reach out to maintainers

Thank you for contributing! 🎉
