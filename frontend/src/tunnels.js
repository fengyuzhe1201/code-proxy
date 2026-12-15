export const modes = [
  { id: 'ngrok', example: 'https://your-domain.ngrok-free.dev', name: 'ngrok', note: 'fixedDevDomain', link: 'https://dashboard.ngrok.com/get-started/your-authtoken' },
  { id: 'cloudflare-quick', example: 'https://your-tunnel.trycloudflare.com', name: 'Cloudflare Quick', note: 'temporaryURLNoToken' },
  { id: 'cloudflare-named', example: 'https://api.example.com', name: 'Cloudflare Named', note: 'yourOwnHostname', link: 'https://dash.cloudflare.com/' },
  { id: 'tailscale-funnel', example: 'https://device.tailnet.ts.net', name: 'Tailscale Funnel', note: 'publicHTTPSTsNet' }
]
