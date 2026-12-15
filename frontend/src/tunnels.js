export const modes = [
  { id: 'ngrok', example: 'https://your-domain.ngrok-free.dev', name: 'ngrok', note: 'Fixed dev domain', link: 'https://dashboard.ngrok.com/get-started/your-authtoken' },
  { id: 'cloudflare-quick', example: 'https://your-tunnel.trycloudflare.com', name: 'Cloudflare Quick', note: 'Temporary URL · no token' },
  { id: 'cloudflare-named', example: 'https://api.example.com', name: 'Cloudflare Named', note: 'Your own hostname', link: 'https://dash.cloudflare.com/' },
  { id: 'tailscale-funnel', example: 'https://device.tailnet.ts.net', name: 'Tailscale Funnel', note: 'Public HTTPS · ts.net' }
]
