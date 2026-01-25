// Configuration for CTAs and form submission
export const config = {
  // Calendar booking URL (e.g., Calendly, Cal.com, etc.)
  // Set this to your actual calendar URL or leave as placeholder
  calendarUrl:
    import.meta.env.PUBLIC_CALENDAR_URL ||
    'https://calendly.com/your-username/kubernetes-rca-pilot',

  // Form submission endpoint (Netlify Forms, Formspree, etc.)
  // Leave empty to use mailto fallback
  formEndpoint: import.meta.env.PUBLIC_FORM_ENDPOINT || '',

  // Contact email for mailto fallback
  contactEmail: import.meta.env.PUBLIC_CONTACT_EMAIL || 'pilot@example.com',
};
