import { defineConfig } from '@playwright/test'

// The smoke test, against the pages and the Kogo server already
// running (README.md, Run it).
export default defineConfig({
  testDir: './e2e',
  workers: 1,
  use: { baseURL: 'http://localhost:5641' },
})
