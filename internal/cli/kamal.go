package cli

import (
	"fmt"
	"regexp"
	"strings"
)

var slugNonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func kamalSlug(name string) string {
	s := slugNonAlnum.ReplaceAllString(strings.ToLower(name), "-")
	return strings.Trim(s, "-")
}

func kamalDeployYml(name string) string {
	slug := kamalSlug(name)
	return fmt.Sprintf(`# Kamal deployment configuration for %s (Go).
#
# izen new writes this at the project root as a starting point: fill in the
# server, host and registry. The image is built from the project-root Dockerfile.
#
#   kamal -c config/deploy.yml setup    # first time; then: deploy
#
# Docs: https://kamal-deploy.org/docs/configuration/

# Name of the application. Used to uniquely configure containers.
service: %s

# Name of the container image.
image: %s

# Deploy to these servers.
servers:
  web:
    - 192.168.0.1

# Enable SSL auto certification via Let's Encrypt.
proxy:
  ssl: true
  host: example.com
  app_port: 3000
  healthcheck:
    path: /health
    interval: 5
    timeout: 5

# Credentials for the image host.
registry:
  server: localhost:5555

builder:
  arch: amd64

env:
  clear:
    APP_ENV: production
    # Run recurring izengo.Scheduler jobs in the web container.
    # SCHEDULER: "1"
  secret:
    - SESSION_SECRET
    - APP_ENCRYPTION_KEY

volumes:
  - "%s_storage:/app/storage"

aliases:
  shell: app exec --interactive --reuse "sh"
  logs: app logs -f
`, name, slug, slug, slug)
}

func kamalSecrets() string {
	return `# Secrets for config/deploy.yml. Export the values before running ` + "`kamal deploy`" + `;
# do not paste raw credentials here.
SESSION_SECRET=$SESSION_SECRET
APP_ENCRYPTION_KEY=$APP_ENCRYPTION_KEY
`
}
