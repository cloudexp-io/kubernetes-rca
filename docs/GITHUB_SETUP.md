# GitHub Repository Setup Guide

This guide provides step-by-step instructions for configuring GitHub settings for the Kubernetes RCA OSS repository.

## Table of Contents

1. [Repository Settings](#repository-settings)
2. [Branch Protection Rules](#branch-protection-rules)
3. [GitHub Actions Settings](#github-actions-settings)
4. [Security Settings](#security-settings)
5. [Community Features](#community-features)
6. [Issue and PR Templates](#issue-and-pr-templates)
7. [Dependabot Configuration](#dependabot-configuration)
8. [Secrets and Variables](#secrets-and-variables)
9. [Package Registry Settings](#package-registry-settings)
10. [Repository Topics and Description](#repository-topics-and-description)

---

## Repository Settings

### 1. General Settings

Navigate to: **Settings → General**

#### Basic Information
- ✅ **Repository name**: `kubernetes-rca`
- ✅ **Description**: `AI-Assisted Root Cause Analysis Operator for Kubernetes`
- ✅ **Visibility**: Public (for OSS)
- ✅ **Template repository**: Unchecked (unless you want to allow others to use this as a template)

#### Features
Enable/disable the following:
- ✅ **Issues**: Enabled
- ✅ **Projects**: Optional (enable if you want project boards)
- ✅ **Wiki**: Disabled (use docs/ folder instead)
- ✅ **Discussions**: Enabled (for community Q&A)
- ✅ **Sponsorships**: Optional (enable if you want to accept sponsorships)
- ✅ **Packages**: Enabled (for GitHub Container Registry)

#### Pull Requests
- ✅ **Allow merge commits**: Enabled
- ✅ **Allow squash merging**: Enabled (recommended for cleaner history)
- ✅ **Allow rebase merging**: Enabled
- ✅ **Default to pull request template**: Enabled
- ✅ **Always suggest updating pull request branches**: Enabled
- ✅ **Allow auto-merge**: Enabled (with branch protection)
- ✅ **Automatically delete head branches**: Enabled (cleanup after merge)

#### Archive this repository
- ❌ Leave unchecked (unless archiving)

---

## Branch Protection Rules

Navigate to: **Settings → Branches → Add rule**

### Main Branch Protection

Create a rule for `main` (and `master` if it exists):

#### Branch name pattern
```
main
```

#### Protect matching branches
✅ **Require a pull request before merging**
- ✅ Require approvals: **1** (or more based on your team size)
- ✅ Dismiss stale pull request approvals when new commits are pushed
- ✅ Require review from Code Owners (if you have CODEOWNERS file)
- ✅ Restrict who can dismiss pull request reviews: Repository admins

✅ **Require status checks to pass before merging**
- ✅ Require branches to be up to date before merging
- ✅ Status checks to require:
  - `Format Check` (from CI workflow)
  - `Lint` (from CI workflow)
  - `Test` (from CI workflow)
  - `Controller-Gen Check` (from CI workflow)

✅ **Require conversation resolution before merging**

✅ **Require signed commits** (optional, but recommended for security)

✅ **Require linear history** (optional, if you prefer linear history)

✅ **Include administrators** (apply rules to admins too)

✅ **Do not allow bypassing the above settings**

#### Allow force pushes
- ❌ **Never** (for main branch)

#### Allow deletions
- ❌ **Never** (for main branch)

---

## GitHub Actions Settings

Navigate to: **Settings → Actions → General**

### Actions permissions
- ✅ **Allow all actions and reusable workflows**
  - Or restrict to specific actions if you prefer tighter security

### Workflow permissions
- ✅ **Read and write permissions** (required for release workflow)
  - ✅ Allow GitHub Actions to create and approve pull requests

### Artifact and log retention
- **Days**: 90 (or your preference)
- **Minimum**: 1 day

### Fork pull request workflows
- ✅ **Run workflows from fork pull requests**
  - ⚠️ **Require approval for first-time contributors** (recommended for security)

### Workflow run notifications
- Configure as needed for your team

---

## Security Settings

Navigate to: **Settings → Security**

### Code security and analysis

#### Dependency graph
- ✅ **Enable dependency graph** (already enabled for public repos)

#### Dependabot alerts
- ✅ **Enable Dependabot alerts**
- ✅ **Enable Dependabot security updates**

#### Code scanning
- ✅ **Set up code scanning** (recommended)
  - Use GitHub Advanced Security or third-party tools
  - Consider enabling:
    - CodeQL analysis
    - Secret scanning
    - Dependency review

#### Secret scanning
- ✅ **Enable secret scanning** (automatically enabled for public repos)

### Private vulnerability reporting
- ✅ **Enable private vulnerability reporting** (allows security researchers to report vulnerabilities privately)

---

## Community Features

Navigate to: **Settings → General → Community**

### Code of Conduct
- ✅ Already have `CODE_OF_CONDUCT.md` in root
- Verify it's detected by GitHub

### Contributing Guidelines
- ✅ Already have `CONTRIBUTING.md` in root
- Verify it's detected by GitHub

### License
- ✅ Already have `LICENSE` file (Apache 2.0)
- Verify it's detected by GitHub

### Issue Templates
- See [Issue and PR Templates](#issue-and-pr-templates) section below

### Pull Request Templates
- See [Issue and PR Templates](#issue-and-pr-templates) section below

---

## Issue and PR Templates

Navigate to: **Settings → General → Issues** or create files in `.github/`

### Issue Templates

Create `.github/ISSUE_TEMPLATE/` directory with the following templates:

#### Bug Report Template
Create: `.github/ISSUE_TEMPLATE/bug_report.yml`

```yaml
name: Bug Report
description: File a bug report
title: "[Bug]: "
labels: ["bug", "needs-triage"]
body:
  - type: markdown
    attributes:
      value: |
        Thanks for taking the time to fill out this bug report!
  - type: textarea
    id: description
    attributes:
      label: Description
      description: A clear and concise description of what the bug is.
      placeholder: Describe the bug...
    validations:
      required: true
  - type: textarea
    id: reproduction
    attributes:
      label: Steps to Reproduce
      description: Steps to reproduce the behavior
      placeholder: |
        1. Go to '...'
        2. Click on '...'
        3. See error
    validations:
      required: true
  - type: textarea
    id: expected
    attributes:
      label: Expected Behavior
      description: What you expected to happen
    validations:
      required: true
  - type: textarea
    id: actual
    attributes:
      label: Actual Behavior
      description: What actually happened
    validations:
      required: true
  - type: textarea
    id: environment
    attributes:
      label: Environment
      description: |
        - Kubernetes version: 
        - OS: 
        - Operator version:
        - Controller version:
        - Worker version:
      value: |
        - Kubernetes version: 
        - OS: 
        - Operator version: 
        - Controller version: 
        - Worker version: 
    validations:
      required: true
  - type: textarea
    id: logs
    attributes:
      label: Logs
      description: Relevant logs, error messages, or screenshots
      render: shell
  - type: textarea
    id: additional
    attributes:
      label: Additional Context
      description: Any other context about the problem
```

#### Feature Request Template
Create: `.github/ISSUE_TEMPLATE/feature_request.yml`

```yaml
name: Feature Request
description: Suggest an idea for this project
title: "[Feature]: "
labels: ["enhancement", "needs-triage"]
body:
  - type: markdown
    attributes:
      value: |
        Thanks for suggesting a new feature!
  - type: textarea
    id: problem
    attributes:
      label: Problem Statement
      description: What problem does this feature solve?
      placeholder: I'm always frustrated when...
    validations:
      required: true
  - type: textarea
    id: solution
    attributes:
      label: Proposed Solution
      description: Describe the solution you'd like
      placeholder: I would like to see...
    validations:
      required: true
  - type: textarea
    id: alternatives
    attributes:
      label: Alternatives Considered
      description: Describe any alternative solutions or features you've considered
  - type: textarea
    id: context
    attributes:
      label: Additional Context
      description: Add any other context, mockups, or examples
```

#### Question Template
Create: `.github/ISSUE_TEMPLATE/question.yml`

```yaml
name: Question
description: Ask a question about the project
title: "[Question]: "
labels: ["question"]
body:
  - type: markdown
    attributes:
      value: |
        Have a question? We're here to help!
        
        For general questions, consider using [GitHub Discussions](https://github.com/cloudexp-io/kubernetes-rca/discussions) instead.
  - type: textarea
    id: question
    attributes:
      label: Question
      description: What would you like to know?
      placeholder: Your question here...
    validations:
      required: true
  - type: textarea
    id: context
    attributes:
      label: Additional Context
      description: Any additional context, examples, or related issues
```

### Pull Request Template

Create: `.github/pull_request_template.md`

```markdown
## Description

<!-- Provide a brief description of your changes -->

## Type of Change

<!-- Mark the relevant option with an "x" -->

- [ ] Bug fix (non-breaking change which fixes an issue)
- [ ] New feature (non-breaking change which adds functionality)
- [ ] Breaking change (fix or feature that would cause existing functionality to not work as expected)
- [ ] Documentation update
- [ ] Refactoring (no functional changes)
- [ ] Performance improvement
- [ ] Test update

## Related Issues

<!-- Link related issues using "Closes #123" or "Fixes #123" -->

Closes #

## Changes Made

<!-- Describe the changes in detail -->

## Testing

<!-- Describe how you tested your changes -->

- [ ] Unit tests added/updated
- [ ] Integration tests added/updated
- [ ] Manual testing performed
- [ ] All tests pass locally

## Checklist

<!-- Mark completed items with an "x" -->

- [ ] My code follows the project's style guidelines
- [ ] I have performed a self-review of my code
- [ ] I have commented my code, particularly in hard-to-understand areas
- [ ] I have updated the documentation accordingly
- [ ] My changes generate no new warnings
- [ ] I have added tests that prove my fix is effective or that my feature works
- [ ] New and existing unit tests pass locally with my changes
- [ ] Any dependent changes have been merged and published

## Screenshots (if applicable)

<!-- Add screenshots to help explain your changes -->

## Additional Notes

<!-- Any additional information that reviewers should know -->
```

### Issue Template Config

Create: `.github/ISSUE_TEMPLATE/config.yml`

```yaml
blank_issues_enabled: false
contact_links:
  - name: 💬 GitHub Discussions
    url: https://github.com/cloudexp-io/kubernetes-rca/discussions
    about: Ask questions and discuss ideas with the community
  - name: 📖 Documentation
    url: https://github.com/cloudexp-io/kubernetes-rca/tree/main/docs
    about: Check our documentation for answers
```

---

## Dependabot Configuration

Create: `.github/dependabot.yml`

```yaml
version: 2
updates:
  # Enable version updates for Go
  - package-ecosystem: "gomod"
    directory: "/"
    schedule:
      interval: "weekly"
      day: "monday"
      time: "09:00"
    open-pull-requests-limit: 10
    reviewers:
      - "cloudexp-io/maintainers"
    labels:
      - "dependencies"
      - "go"
    commit-message:
      prefix: "chore"
      include: "scope"

  # Enable version updates for GitHub Actions
  - package-ecosystem: "github-actions"
    directory: "/"
    schedule:
      interval: "weekly"
      day: "monday"
      time: "09:00"
    open-pull-requests-limit: 5
    reviewers:
      - "cloudexp-io/maintainers"
    labels:
      - "dependencies"
      - "github-actions"
    commit-message:
      prefix: "chore"
      include: "scope"

  # Enable version updates for Docker
  - package-ecosystem: "docker"
    directory: "/cmd/controller"
    schedule:
      interval: "weekly"
      day: "monday"
      time: "09:00"
    open-pull-requests-limit: 5
    reviewers:
      - "cloudexp-io/maintainers"
    labels:
      - "dependencies"
      - "docker"
    commit-message:
      prefix: "chore"
      include: "scope"

  - package-ecosystem: "docker"
    directory: "/cmd/worker"
    schedule:
      interval: "weekly"
      day: "monday"
      time: "09:00"
    open-pull-requests-limit: 5
    reviewers:
      - "cloudexp-io/maintainers"
    labels:
      - "dependencies"
      - "docker"
    commit-message:
      prefix: "chore"
      include: "scope"
```

---

## Secrets and Variables

Navigate to: **Settings → Secrets and variables → Actions**

### Required Secrets

The workflows use `GITHUB_TOKEN` automatically, but verify these are set if needed:

#### For Container Registry (already configured in workflows)
- ✅ `GITHUB_TOKEN` - Automatically provided by GitHub Actions
  - Used for: Pushing to GitHub Container Registry (ghcr.io)

#### Optional Secrets (if you add integrations)
- `SLACK_WEBHOOK_URL` - For Slack notifications (if you add Slack integration to workflows)
- `PAGERDUTY_API_KEY` - For PagerDuty integration (if needed)
- `CODECOV_TOKEN` - If you want to use Codecov (currently using public upload)

### Variables

No repository variables are currently required, but you can add:
- `GO_VERSION` - Currently set in workflow files, but could be a variable
- `DEFAULT_K8S_VERSION` - For testing workflows (if you add K8s testing)

---

## Package Registry Settings

Navigate to: **Settings → Packages**

### GitHub Container Registry (ghcr.io)

Your workflows push to `ghcr.io/cloudexp-io/kubernetes-rca-controller` and `ghcr.io/cloudexp-io/kubernetes-rca-worker`

#### Package Visibility
- ✅ **Public** (for OSS)
  - Navigate to each package → Package settings → Change visibility

#### Package Access Control
- ✅ **Inherit access from repository** (recommended for OSS)
  - Or set specific permissions if needed

#### Package Deletion Policy
- Configure retention policy as needed
- Consider: Keep at least last N versions

---

## Repository Topics and Description

Navigate to: **About** section on repository homepage (click gear icon)

### Topics (Keywords)
Add relevant topics to improve discoverability:

```
kubernetes
kubernetes-operator
root-cause-analysis
rca
ai
machine-learning
crashloopbackoff
pod-restarts
observability
monitoring
go
golang
cncf
cloud-native
```

### Description
```
AI-Assisted Root Cause Analysis Operator for Kubernetes
```

### Website (if applicable)
```
https://github.com/cloudexp-io/kubernetes-rca
```

### Social Preview
- Upload a custom image (1280x640px recommended) for better social media sharing

---

## Additional Recommendations

### 1. CODEOWNERS File

Create: `.github/CODEOWNERS`

```
# Global owners
* @cloudexp-io/maintainers

# Specific paths
/.github/ @cloudexp-io/maintainers
/docs/ @cloudexp-io/maintainers
/deploy/ @cloudexp-io/maintainers
/api/ @cloudexp-io/maintainers
/cmd/ @cloudexp-io/maintainers
/internal/ @cloudexp-io/maintainers
```

### 2. Stale Bot Configuration (Optional)

Create: `.github/stale.yml` (if using Stale bot)

```yaml
# Number of days of inactivity before an issue becomes stale
daysUntilStale: 60
# Number of days of inactivity before a stale issue is closed
daysUntilClose: 7
# Issues with these labels will never be considered stale
exemptLabels:
  - pinned
  - security
  - "good first issue"
# Label to use when marking an issue as stale
staleLabel: stale
# Comment to post when marking an issue as stale
markComment: >
  This issue has been automatically marked as stale because it has not had
  recent activity. It will be closed if no further activity occurs. Thank you
  for your contributions.
# Comment to post when closing a stale issue
closeComment: >
  This issue was automatically closed due to inactivity. If you believe this
  is still relevant, please feel free to reopen or create a new issue.
```

### 3. Release Notes Configuration

GitHub can auto-generate release notes. Configure at:
**Settings → General → Features → Releases**

- ✅ **Automatically generate release notes** (optional, you're already generating them in workflow)

### 4. Discussion Categories

Navigate to: **Discussions → Categories**

Create categories:
- 💬 **General** - General discussions
- 💡 **Ideas** - Feature ideas and suggestions
- ❓ **Q&A** - Questions and answers
- 🎉 **Show and Tell** - Share your use cases
- 📢 **Announcements** - Project announcements

### 5. Security Policy

Create: `.github/SECURITY.md`

```markdown
# Security Policy

## Supported Versions

| Version | Supported          |
| ------- | ------------------ |
| 0.1.x   | :white_check_mark: |
| < 0.1   | :x:                |

## Reporting a Vulnerability

Please report security vulnerabilities privately by:

1. Using GitHub's [Private Vulnerability Reporting](https://github.com/cloudexp-io/kubernetes-rca/security/advisories/new)
2. Or emailing security@cloudexp.io (if you have a security contact)

Please include:
- Description of the vulnerability
- Steps to reproduce
- Potential impact
- Suggested fix (if any)

We will respond within 48 hours and work with you to address the issue.
```

### 6. Funding Configuration (Optional)

If you want to accept sponsorships, create: `.github/FUNDING.yml`

```yaml
# These are supported funding model platforms

github: # Replace with up to 4 GitHub Sponsors-enabled usernames e.g., [user1, user2]
patreon: # Replace with a single Patreon username
open_collective: # Replace with a single Open Collective username
ko_fi: # Replace with a single Ko-fi username
tidelift: # Replace with a single Tidelift platform-name/package-name e.g., npm/babel
community_bridge: # Replace with a single Community Bridge project-name e.g., cloud-foundry
custom: # Replace with up to 4 custom sponsorship URLs e.g., ['link1', 'link2']
```

---

## Verification Checklist

After completing the setup, verify:

- [ ] Repository is public
- [ ] Issues and Discussions are enabled
- [ ] Branch protection rules are active for `main`
- [ ] CI workflows run on pull requests
- [ ] Release workflow creates releases correctly
- [ ] Container images are pushed to ghcr.io
- [ ] Issue templates appear when creating new issues
- [ ] PR template appears when creating pull requests
- [ ] Dependabot is creating PRs (after first run)
- [ ] Code of Conduct and Contributing guidelines are detected
- [ ] License is detected
- [ ] Security policy is accessible
- [ ] Topics are added to repository
- [ ] Package visibility is set to public

---

## Troubleshooting

### Workflows not running
- Check Actions permissions in Settings → Actions → General
- Verify workflow files are in `.github/workflows/`
- Check branch protection doesn't block workflows

### Container images not accessible
- Verify package visibility is set to public
- Check GitHub Actions has `packages: write` permission
- Verify registry path matches in workflows

### Dependabot not creating PRs
- Wait 24-48 hours after initial setup
- Check `.github/dependabot.yml` syntax
- Verify Dependabot is enabled in Security settings

### Branch protection blocking merges
- Verify required status checks match workflow job names exactly
- Check that workflows have proper permissions
- Ensure "Require branches to be up to date" is configured correctly

### Workflow Optimization

The workflows have been optimized to prevent duplicate runs, especially for Dependabot PRs:

#### Dependabot PR Handling
- **CI Workflow**: Format, lint, and controller-gen checks are skipped for Dependabot PRs (they only update dependencies)
- **Test Job**: Still runs for Dependabot PRs to ensure dependency updates don't break functionality
- **Release Workflow**: Automatically skipped for:
  - Dependabot PRs
  - Commits starting with `chore(deps):` or `chore: bump`
  - Commits containing `[skip release]`
  - Commits from Dependabot author

#### Build and Push Optimization
- Removed duplicate `workflow_run` trigger (tag push is sufficient)
- Only triggers on:
  - Tag pushes (when Release workflow creates a tag)
  - Manual `workflow_dispatch` trigger

This prevents duplicate builds when a release is created, reducing CI/CD costs and improving efficiency.

---

## Next Steps

1. **Test the setup**: Create a test PR to verify all checks pass
2. **Monitor workflows**: Watch the first few PRs to ensure everything works
3. **Review Dependabot PRs**: Set up auto-merge rules if desired
4. **Engage community**: Respond to issues and discussions promptly
5. **Iterate**: Adjust settings based on community feedback

---

## Resources

- [GitHub Docs: Repository Settings](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features)
- [GitHub Docs: Branch Protection](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches)
- [GitHub Docs: GitHub Actions](https://docs.github.com/en/actions)
- [GitHub Docs: Dependabot](https://docs.github.com/en/code-security/dependabot)
- [GitHub Docs: Security](https://docs.github.com/en/code-security)

---

**Last Updated**: 2026-01-25
