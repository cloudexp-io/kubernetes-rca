# Semantic Versioning

This project uses automatic semantic versioning based on [Conventional Commits](https://www.conventionalcommits.org/).

## How It Works

The release workflow automatically:
1. Analyzes commits since the last release
2. Determines the version bump type based on commit messages
3. Creates a git tag and GitHub release
4. Starts from version **1.0.0**

## Version Bump Rules

The version is automatically bumped based on commit message prefixes:

- **Major** (1.0.0 → 2.0.0): Breaking changes
  - Commits with `BREAKING CHANGE:` in the footer
  - Commits with `feat!:` or `major:` prefix
  
- **Minor** (1.0.0 → 1.1.0): New features
  - Commits with `feat:` prefix
  
- **Patch** (1.0.0 → 1.0.1): Bug fixes
  - Commits with `fix:` prefix

## Commit Message Format

Use conventional commit format:

```
<type>(<scope>): <subject>

<body>

<footer>
```

### Examples

```bash
# Major version bump (breaking change)
git commit -m "feat!: change API response format"

# Minor version bump (new feature)
git commit -m "feat: add support for custom notifiers"

# Patch version bump (bug fix)
git commit -m "fix: resolve memory leak in event collector"
```

## Manual Release

You can manually trigger a release from the GitHub Actions tab:
1. Go to Actions → Release workflow
2. Click "Run workflow"
3. Select the branch and click "Run workflow"

## Version File

The `VERSION` file contains the current base version (1.0.0). This is used as a fallback if no git tags exist yet.

## Workflow

1. Developer makes commits using conventional commit format
2. Push to `main`/`master` branch
3. CI workflow runs and must pass
4. Release workflow automatically:
   - Analyzes commits
   - Calculates next version
   - Creates git tag (e.g., `v1.0.1`)
   - Creates GitHub release
5. Build-and-push workflow runs and builds Docker images with the new version tag
