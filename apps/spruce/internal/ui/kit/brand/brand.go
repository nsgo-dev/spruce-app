// Package brand has the marks of programs that come without an icon of their own, as those of the command line do.
package brand

import (
	"path"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	ailogo "github.com/yldm-ai/ai-logo/nsgo"
)

// marks are the brands of commands whose name is not that of their mark.
var marks = map[string]string{
	"node": "nodejs", "rustc": "rust", "cargo": "rust", "rustup": "rust", "rust-analyzer": "rust", "gopls": "go", "gofmt": "go", "java": "openjdk", "javac": "openjdk", "tsc": "typescript", "tsserver": "typescript", "pythonw": "python",
	"dockerd": "docker", "docker-compose": "docker", "docker-proxy": "docker", "com.docker.backend": "docker", "kubectl": "kubernetes", "kubelet": "kubernetes",
	"postgres": "postgresql", "psql": "postgresql", "redis-server": "redis", "redis-cli": "redis", "mysqld": "mysql", "mariadbd": "mariadb", "mongod": "mongodb", "mongosh": "mongodb", "sqlite3": "sqlite", "rabbitmq-server": "rabbitmq",
	"codex-code-mode-host": "codex", "gemini": "geminicli", "copilot": "githubcopilot", "cursor-agent": "cursor", "qwen-code": "qwen", "kiro-cli": "kiro", "everyapi-computer-use-macos": "everyapi", "lms": "lmstudio",
	"gh": "github", "glab": "gitlab", "brew": "homebrew", "turbo": "turborepo", "next-server": "nextjs", "tailscaled": "tailscale", "cloudflared": "cloudflare", "wrangler": "cloudflare", "zerotier-one": "zerotier", "wg": "wireguard", "wireguard-go": "wireguard",
	"adb": "android", "clang": "llvm", "clangd": "llvm", "lldb": "llvm", "beam.smp": "erlang", "ghc": "haskell", "jupyter-lab": "jupyter", "conda": "anaconda", "uvx": "uv", "npx": "npm", "pnpx": "pnpm", "ffprobe": "ffmpeg", "nix": "nixos", "nix-daemon": "nixos", "sourcekit-lsp": "swift", "swiftc": "swift", "swift-frontend": "swift",
	"httpd": "apache", "ant": "apacheant", "couchdb": "apachecouchdb", "groovy": "apachegroovy", "solr": "apachesolr", "nats-server": "nats", "cockroach": "cockroachdb", "clickhouse-server": "clickhouse", "surreal": "surrealdb",
	"gfortran": "fortran", "nu": "nushell", "oxlint": "oxc", "oxfmt": "oxc", "gem": "rubygems", "mvn": "maven", "mvnd": "maven", "bazelisk": "bazel", "clj": "clojure", "port": "macports", "svn": "subversion", "svnserve": "subversion", "p4": "perforce", "p4d": "perforce",
	"istioctl": "istio", "containerd-shim-runc-v2": "containerd", "ansible-playbook": "ansible", "argocd": "argo", "buildkite-agent": "buildkite", "pihole-ftl": "pihole", "qemu-img": "qemu", "qemu-system-aarch64": "qemu", "qemu-system-x86_64": "qemu",
	"op": "onepassword", "bw": "bitwarden", "tor": "torproject", "transmission-daemon": "transmission", "transmission-cli": "transmission", "tshark": "wireshark", "dumpcap": "wireshark", "chromedriver": "chrome", "wezterm-gui": "wezterm", "wezterm-mux-server": "wezterm",
	"gcloud": "googlecloud", "az": "azure", "doctl": "digitalocean", "hcloud": "hetzner", "hf": "huggingface", "huggingface-cli": "huggingface", "sentry-cli": "sentry",
}

// plain are the commands named as their mark is. A mark's name alone is no reason to draw it: many are common words.
var plain = names("alacritty", "amp", "ansible", "antigravity", "apache", "argo", "aws", "bash", "bazel", "biome", "bun", "caddy", "celery", "cilium", "circleci", "claude", "clickhouse", "cline", "clojure", "cmake", "codebuddy", "codex", "consul", "containerd", "crystal", "curl", "dart", "deno", "docker", "dotnet", "duckdb", "electron", "elixir", "envoy", "erlang", "esbuild", "eslint", "etcd", "everyapi", "fastlane", "ffmpeg", "firebase", "fluentd", "flutter", "ghostty", "git", "gitea", "go", "goose", "gradle", "grafana", "grok", "gunicorn", "helm", "htop", "hugo", "influxdb", "jaeger", "jekyll", "julia", "k3s", "kimi", "kiro", "kotlin", "logstash", "lua", "maven", "meilisearch", "milvus", "minio", "mise", "mosquitto", "mysql", "nats", "neo4j", "netlify", "nginx", "ngrok", "nim", "nodemon", "nomad", "npm", "ocaml", "ollama", "openclaw", "opencode", "openvpn", "perl", "pm2", "pnpm", "podman", "poetry", "prettier", "prisma", "prometheus", "pulumi", "pytest", "python", "qdrant", "qwen", "railway", "rclone", "ruff", "rust", "scala", "starship", "streamlit", "stripe", "supabase", "swift", "syncthing", "tailscale", "terraform", "tmux", "traefik", "uv", "vagrant", "vault", "vercel", "vim", "vite", "wezterm", "yarn", "zsh")

// inked are the marks whose own colours are lost on a light or on a dark ground, so they take that of the text.
var inked = names("circleci", "cmake", "curl", "dotnet", "elixir", "erlang", "haskell", "kimi", "logstash", "mosquitto", "mysql", "prisma", "sentry", "sqlite", "wireguard")

func names(list ...string) map[string]bool {
	set := make(map[string]bool, len(list))
	for _, name := range list {
		set[name] = true
	}
	return set
}

// Of is the mark of the program at file run as command, nil for one that has none.
func Of(command, file string) *core.SVG {
	for _, name := range []string{command, path.Base(strings.ReplaceAll(file, `\`, "/"))} {
		id := markOf(name)
		if id == "" {
			continue
		}
		if svg, err := ailogo.Parse(id, ailogo.Color); err == nil && !inked[id] {
			return svg
		}
		// A mark without colours takes that of the text, as an inked one does.
		if svg, err := ailogo.Parse(id, ailogo.Mono); err == nil {
			return svg
		}
	}
	return nil
}

// markOf is the name of the mark for the command called name, "" for none. A command may carry its version, as python3.14 does, and a login shell starts with a dash.
func markOf(name string) string {
	name = strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(name), ".exe"), "-")
	for _, n := range []string{name, strings.TrimRight(name, "0123456789.-")} {
		if id := marks[n]; id != "" {
			return id
		}
		if plain[n] {
			return n
		}
	}
	return ""
}

// Mark draws mark as large as an app's icon of size points looks, which has a margin of its own. One of a single colour is drawn in ink.
func Mark(mark *core.SVG, size core.Points, ink core.Color) core.Node {
	return core.View{AccessibilityElementsHidden: func() bool { return true }, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink}, Children: []core.Node{
		core.Icon{SVG: mark, Style: core.Style{Width: core.Pt(size * 0.85), Height: core.Pt(size * 0.85), Color: ink}},
	}}
}
