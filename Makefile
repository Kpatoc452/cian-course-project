COMPOSE ?= docker compose

.PHONY: up deploy init build db stop down logs ps test bench

up deploy: init
	$(COMPOSE) up --build --detach --wait

# Never overwrite an existing .env or reset a password on an existing volume.
init: .env
ifeq ($(OS),Windows_NT)
	@powershell.exe -NoProfile -NonInteractive -Command "$$ErrorActionPreference='Stop'; if (!(Select-String -Quiet -Path .env -Pattern '^\s*(export\s+)?APP_DB_PASSWORD\s*=')) { [IO.File]::AppendAllText('.env',[Environment]::NewLine+'APP_DB_PASSWORD='+[guid]::NewGuid().ToString('N')+[Environment]::NewLine) }"
else
	@if ! grep -Eq '^[[:space:]]*(export[[:space:]]+)?APP_DB_PASSWORD[[:space:]]*=' .env; then \
		app=$$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n'); \
		test "$${#app}" = 32 && printf '\nAPP_DB_PASSWORD=%s\n' "$$app" >> .env; \
	fi
endif

.env:
ifeq ($(OS),Windows_NT)
	@powershell.exe -NoProfile -NonInteractive -Command "$$ErrorActionPreference='Stop'; $$db=$$env:POSTGRES_PASSWORD; if (!$$db) { $$db=[guid]::NewGuid().ToString('N') }; if ($$db -match '[^a-zA-Z0-9._-]') { throw 'Set this password manually in .env' }; $$admin=[guid]::NewGuid().ToString('N'); New-Item -Path .env -ItemType File -Value ('POSTGRES_PASSWORD='+$$db+[Environment]::NewLine+'ADMIN_PASSWORD='+$$admin+[Environment]::NewLine) | Out-Null"
else
	@set -eC; umask 077; \
	db=$$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n'); \
	admin=$$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n'); \
	test "$${#db}" = 32 && test "$${#admin}" = 32 || exit 1; \
	db=$${POSTGRES_PASSWORD:-$$db}; \
	case "$$db" in *[!a-zA-Z0-9._-]*) echo 'Set this password manually in .env' >&2; exit 1;; esac; \
	printf 'POSTGRES_PASSWORD=%s\nADMIN_PASSWORD=%s\n' "$$db" "$$admin" > .env
endif

build: init
	$(COMPOSE) build api

db: init
	$(COMPOSE) up --detach --wait db

stop:
	$(COMPOSE) stop

down:
	$(COMPOSE) down

ps:
	$(COMPOSE) ps

logs:
	$(COMPOSE) logs --follow --tail=100

test:
	go test -count=1 ./...

SCALE ?= 1
BENCH_OUT ?= bench/local
bench: db
	go run ./cmd/bench -scale $(SCALE) -out "$(BENCH_OUT)"
.PHONY: bench-gist
bench-gist: db
	go run ./cmd/bench -gist -scale $(SCALE) -out "$(BENCH_OUT)/gist"
