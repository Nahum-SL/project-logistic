#!/usr/bin/env bash
#
# End-to-end smoke test for the documents module against a running API and a
# real MariaDB. It creates its own fixtures (supplier, purchases, vehicles) with
# a unique run ID, so it can be executed repeatedly against a development
# database. There is no delete endpoint, so fixtures are left in place.
#
# Usage:
#   scripts/smoke-documents.sh                       # http://127.0.0.1:8080
#   BASE_URL=http://127.0.0.1:8080 scripts/smoke-documents.sh
#
# Requirements: bash, curl, jq.

set -uo pipefail

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
V1="/api/v1"
RUN_ID="$(date +%s)"
MISSING_ID=999999999

for dependency in curl jq; do
	if ! command -v "$dependency" >/dev/null 2>&1; then
		echo "missing dependency: $dependency" >&2
		exit 2
	fi
done

BODY_FILE="$(mktemp)"
trap 'rm -f "$BODY_FILE"' EXIT

STATUS=""
BODY=""
PASS=0
FAIL=0

# request METHOD PATH [JSON_BODY] [CONTENT_TYPE]
# Sets STATUS and BODY. Never aborts the script on an HTTP error status.
request() {
	local method=$1 path=$2 body=${3-} content_type=${4-application/json}
	local args=(-sS -o "$BODY_FILE" -w '%{http_code}' -X "$method" "$BASE_URL$path")

	if [[ -n "$body" ]]; then
		args+=(-H "Content-Type: $content_type" --data "$body")
	fi

	if ! STATUS="$(curl "${args[@]}")"; then
		STATUS="000"
	fi

	BODY="$(<"$BODY_FILE")"
}

ok() {
	PASS=$((PASS + 1))
	printf '  \033[32mPASS\033[0m %s\n' "$1"
}

bad() {
	FAIL=$((FAIL + 1))
	printf '  \033[31mFAIL\033[0m %s\n' "$1"
	printf '       status=%s body=%s\n' "$STATUS" "$BODY"
}

expect_status() {
	if [[ "$STATUS" == "$2" ]]; then
		ok "$1 (HTTP $2)"
	else
		bad "$1 (expected HTTP $2)"
	fi
}

# expect_jq LABEL JQ_FILTER: the filter must evaluate to true on the last body.
expect_jq() {
	if jq -e "$2" >/dev/null 2>&1 <<<"$BODY"; then
		ok "$1"
	else
		bad "$1 (jq: $2)"
	fi
}

# fatal aborts: later steps depend on the fixture that could not be created.
fatal() {
	printf '\n\033[31mFATAL\033[0m %s\n' "$1" >&2
	printf 'status=%s body=%s\n' "$STATUS" "$BODY" >&2
	exit 1
}

section() {
	printf '\n== %s\n' "$1"
}

CHECKSUM_UPPER="$(printf 'A%.0s' $(seq 1 64))"
CHECKSUM_LOWER="$(printf 'a%.0s' $(seq 1 64))"

# ---------------------------------------------------------------------------
section "Readiness"

request GET /health/ready
expect_status "API is ready and can reach the database" 200

[[ "$STATUS" == "200" ]] || fatal "API is not ready at $BASE_URL"

# ---------------------------------------------------------------------------
section "Fixtures (supplier, purchases, vehicles)"

request POST "$V1/suppliers" \
	"{\"legal_name\":\"Smoke Supplier $RUN_ID\",\"tax_id\":\"SMK$RUN_ID\"}"
[[ "$STATUS" == "201" ]] || fatal "could not create supplier (adjust the payload to the suppliers contract)"
SUPPLIER_ID="$(jq -r '.id' <<<"$BODY")"
ok "supplier created (id $SUPPLIER_ID)"

request POST "$V1/purchases" "{
	\"supplier_id\": $SUPPLIER_ID,
	\"currency_code\": \"USD\",
	\"purchase_date\": \"2026-11-24\",
	\"items\": [
		{\"description\": \"Smoke vehicle $RUN_ID\", \"quantity\": 2, \"unit_price\": \"25000.00\"}
	]
}"
[[ "$STATUS" == "201" ]] || fatal "could not create purchase"
PURCHASE_ID="$(jq -r '.id' <<<"$BODY")"
ITEM_ID="$(jq -r '.items[0].id' <<<"$BODY")"
ok "purchase created (id $PURCHASE_ID, item $ITEM_ID)"

request POST "$V1/purchases" "{
	\"supplier_id\": $SUPPLIER_ID,
	\"currency_code\": \"USD\",
	\"items\": []
}"
[[ "$STATUS" == "201" ]] || fatal "could not create the second (empty) purchase"
EMPTY_PURCHASE_ID="$(jq -r '.id' <<<"$BODY")"
ok "purchase without documents created (id $EMPTY_PURCHASE_ID)"

request POST "$V1/vehicles" "{
	\"purchase_item_id\": $ITEM_ID,
	\"identifier_type\": \"VIN\",
	\"vehicle_identifier\": \"SMOKE$RUN_ID-1\",
	\"brand\": \"Toyota\",
	\"model\": \"Corolla Cross\",
	\"manufacturing_year\": 2025
}"
[[ "$STATUS" == "201" ]] || fatal "could not create vehicle"
VEHICLE_ID="$(jq -r '.id' <<<"$BODY")"
ok "vehicle created (id $VEHICLE_ID)"

request POST "$V1/vehicles" "{
	\"purchase_item_id\": $ITEM_ID,
	\"identifier_type\": \"VIN\",
	\"vehicle_identifier\": \"SMOKE$RUN_ID-2\"
}"
[[ "$STATUS" == "201" ]] || fatal "could not create the second vehicle"
EMPTY_VEHICLE_ID="$(jq -r '.id' <<<"$BODY")"
ok "vehicle without documents created (id $EMPTY_VEHICLE_ID)"

# ---------------------------------------------------------------------------
section "Create documents"

request POST "$V1/documents" "{
	\"document_type\": \"  Invoice  \",
	\"document_number\": \"INV-$RUN_ID\",
	\"title\": \"  Smoke invoice  \",
	\"issue_date\": \"2026-11-25\",
	\"expiration_date\": \"2027-11-25\",
	\"original_filename\": \"invoice.pdf\",
	\"mime_type\": \"Application/PDF; charset=binary\",
	\"file_size_bytes\": 2048,
	\"storage_key\": \"smoke/$RUN_ID/invoice.pdf\",
	\"checksum_sha256\": \"$CHECKSUM_UPPER\",
	\"purchase_ids\": [$PURCHASE_ID],
	\"vehicle_ids\": [$VEHICLE_ID]
}"
expect_status "create document with purchase and vehicle" 201
DOC1_ID="$(jq -r '.id' <<<"$BODY")"

expect_jq "document type and title are trimmed" \
	'.document_type == "Invoice" and .title == "Smoke invoice"'
expect_jq "MIME type is lowercased without parameters" \
	'.mime_type == "application/pdf"'
expect_jq "checksum is normalized to lowercase" \
	".checksum_sha256 == \"$CHECKSUM_LOWER\""
expect_jq "associations are returned" \
	".purchase_ids == [$PURCHASE_ID] and .vehicle_ids == [$VEHICLE_ID]"
expect_jq "issue date keeps its calendar day (no timezone shift)" \
	'.issue_date | startswith("2026-11-25")'
expect_jq "expiration date keeps its calendar day (no timezone shift)" \
	'.expiration_date | startswith("2027-11-25")'
expect_jq "file size is preserved" '.file_size_bytes == 2048'

request POST "$V1/documents" "{
	\"document_type\": \"Title deed\",
	\"title\": \"Smoke deed\",
	\"purchase_ids\": [$PURCHASE_ID]
}"
expect_status "create document with only a purchase" 201
DOC2_ID="$(jq -r '.id' <<<"$BODY")"
expect_jq "optional fields are null and vehicle_ids is [] (not null)" \
	'.document_number == null and .issue_date == null and .storage_key == null and .vehicle_ids == []'

# ---------------------------------------------------------------------------
section "Read documents"

request GET "$V1/documents/$DOC1_ID"
expect_status "get document by ID" 200
expect_jq "retrieved document has its associations" \
	".id == $DOC1_ID and .purchase_ids == [$PURCHASE_ID] and .vehicle_ids == [$VEHICLE_ID]"

request GET "$V1/documents?limit=2"
expect_status "list documents" 200
expect_jq "list is ordered by id descending (newest first)" \
	".[0].id == $DOC2_ID and .[1].id == $DOC1_ID"
expect_jq "list loads associations for every document" \
	".[1].vehicle_ids == [$VEHICLE_ID] and .[0].vehicle_ids == []"

request GET "$V1/documents?limit=1&offset=1"
expect_status "list with offset" 200
expect_jq "offset skips the newest document" ".[0].id == $DOC1_ID and length == 1"

request GET "$V1/purchases/$PURCHASE_ID/documents"
expect_status "list documents of a purchase" 200
expect_jq "purchase lists both documents, newest first" \
	"map(.id) == [$DOC2_ID, $DOC1_ID]"

request GET "$V1/vehicles/$VEHICLE_ID/documents"
expect_status "list documents of a vehicle" 200
expect_jq "vehicle lists only its document" "map(.id) == [$DOC1_ID]"

request GET "$V1/purchases/$EMPTY_PURCHASE_ID/documents"
expect_status "list documents of an existing purchase without documents" 200
expect_jq "response is an empty array" '. == []'

request GET "$V1/vehicles/$EMPTY_VEHICLE_ID/documents"
expect_status "list documents of an existing vehicle without documents" 200
expect_jq "response is an empty array" '. == []'

# ---------------------------------------------------------------------------
section "Missing resources"

request GET "$V1/documents/$MISSING_ID"
expect_status "get a document that does not exist" 404
expect_jq "public message" '.error == "document not found"'

request GET "$V1/purchases/$MISSING_ID/documents"
expect_status "list documents of a purchase that does not exist" 404
expect_jq "public message" '.error == "purchase not found"'

request GET "$V1/vehicles/$MISSING_ID/documents"
expect_status "list documents of a vehicle that does not exist" 404
expect_jq "public message" '.error == "vehicle not found"'

request POST "$V1/documents" \
	"{\"document_type\":\"Invoice\",\"title\":\"x\",\"purchase_ids\":[$MISSING_ID]}"
expect_status "create with a purchase that does not exist (real foreign key)" 422
expect_jq "public message hides database details" '.error == "purchase not found"'

request POST "$V1/documents" \
	"{\"document_type\":\"Invoice\",\"title\":\"x\",\"vehicle_ids\":[$MISSING_ID]}"
expect_status "create with a vehicle that does not exist (real foreign key)" 422
expect_jq "public message hides database details" '.error == "vehicle not found"'

# ---------------------------------------------------------------------------
section "Transaction rollback"

request GET "$V1/documents?limit=1"
TOP_ID_BEFORE="$(jq -r '.[0].id' <<<"$BODY")"

# The purchase link is inserted first and succeeds; the vehicle link then fails.
# Atomicity means neither the document nor the purchase link may remain.
request POST "$V1/documents" "{
	\"document_type\": \"Invoice\",
	\"title\": \"Must be rolled back\",
	\"purchase_ids\": [$PURCHASE_ID],
	\"vehicle_ids\": [$MISSING_ID]
}"
expect_status "valid purchase + missing vehicle is rejected" 422

request GET "$V1/documents?limit=1"
expect_jq "no document row was left behind" ".[0].id == $TOP_ID_BEFORE"

request GET "$V1/documents/$((TOP_ID_BEFORE + 1))"
expect_status "the ID consumed by the failed insert does not exist" 404

request GET "$V1/purchases/$PURCHASE_ID/documents"
expect_jq "no orphan purchase link was left behind" \
	"map(.id) == [$DOC2_ID, $DOC1_ID]"

# ---------------------------------------------------------------------------
section "Validation and HTTP contract"

request POST "$V1/documents" '{"document_type":"Invoice","title":"x"}'
expect_status "no associations" 400

request POST "$V1/documents" \
	"{\"document_type\":\"Invoice\",\"title\":\"x\",\"purchase_ids\":[$PURCHASE_ID,$PURCHASE_ID]}"
expect_status "duplicate association IDs" 400

request POST "$V1/documents" \
	"{\"document_type\":\"Invoice\",\"title\":\"x\",\"purchase_ids\":[$PURCHASE_ID],\"mime_type\":\"invalid\"}"
expect_status "MIME type without subtype" 400

request POST "$V1/documents" "{
	\"document_type\":\"Invoice\",\"title\":\"x\",\"purchase_ids\":[$PURCHASE_ID],
	\"issue_date\":\"2026-11-25\",\"expiration_date\":\"2026-11-24\"
}"
expect_status "expiration date before issue date" 400

request POST "$V1/documents" \
	"{\"document_type\":\"Invoice\",\"title\":\"x\",\"purchase_ids\":[$PURCHASE_ID],\"issue_date\":\"2026-02-30\"}"
expect_status "impossible calendar date" 400

request POST "$V1/documents" \
	"{\"document_type\":\"Invoice\",\"title\":\"x\",\"purchase_ids\":[$PURCHASE_ID],\"unexpected\":true}"
expect_status "unknown JSON field" 400

request POST "$V1/documents" \
	"{\"document_type\":\"Invoice\",\"title\":\"x\",\"purchase_ids\":[$PURCHASE_ID],\"file_size_bytes\":-1}"
expect_status "negative file size" 400

request POST "$V1/documents" \
	"{\"document_type\":\"Invoice\",\"title\":\"x\",\"purchase_ids\":[$PURCHASE_ID]}" text/plain
expect_status "unsupported Content-Type" 415

request GET "$V1/documents/abc"
expect_status "non-numeric document ID" 400

request GET "$V1/documents/0"
expect_status "zero document ID" 400

request GET "$V1/documents?limit=101"
expect_status "limit above the maximum" 400

request GET "$V1/documents?limit=1&limit=2"
expect_status "repeated query parameter" 400

request PUT "$V1/documents/$DOC1_ID" '{}'
expect_status "unsupported method on an existing route" 405

# ---------------------------------------------------------------------------
printf '\n== Summary: %d passed, %d failed (run %s)\n' "$PASS" "$FAIL" "$RUN_ID"

if ((FAIL > 0)); then
	exit 1
fi