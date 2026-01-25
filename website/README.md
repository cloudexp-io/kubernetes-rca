# Kubernetes RCA Website

Marketing landing page for the Kubernetes RCA operator.

## Local Development

### Prerequisites

- Node.js 18+ and npm

### Setup

1. Install dependencies:

   ```bash
   npm install
   ```

2. (Optional) Configure environment variables:

   ```bash
   cp .env.example .env
   ```

   Edit `.env` to set:
   - `PUBLIC_CALENDAR_URL` - Calendar booking URL (e.g., Calendly, Cal.com)
   - `PUBLIC_FORM_ENDPOINT` - Form submission endpoint (Netlify Forms, Formspree, etc.) or leave empty for mailto fallback
   - `PUBLIC_CONTACT_EMAIL` - Contact email for mailto fallback

3. Start the development server:

   ```bash
   npm run dev
   ```

   The site will be available at `http://localhost:4321`

### Available Commands

- `npm run dev` - Start the development server
- `npm run build` - Build the site for production
- `npm run preview` - Preview the production build locally
- `npm run format` - Format code with Prettier
- `npm run format:check` - Check code formatting

## Tech Stack

- [Astro](https://astro.build/) - Static site framework
- [Tailwind CSS](https://tailwindcss.com/) - Utility-first CSS framework
- TypeScript - Type safety
- Prettier - Code formatting

## Project Structure

```
website/
├── src/
│   └── pages/
│       └── index.astro    # Landing page
├── public/                # Static assets
├── astro.config.mjs       # Astro configuration
├── tailwind.config.mjs    # Tailwind configuration
├── tsconfig.json          # TypeScript configuration
└── package.json
```
