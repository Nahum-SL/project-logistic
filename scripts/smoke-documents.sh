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
# Requirements: bash, curl, jq, sha256sum. The API must have object storage configured (S3_*) 
# and the S3 endpoint must be reachable from this machine.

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
WORK_DIR="$(mktemp -d)"
BODY_FILE="$WORK_DIR/body"
trap 'rm -rf "$WORK_DIR"' EXIT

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

# new_pdf PATH: writes a small, unique PDF-like file.
new_pdf() {
        printf '%%PDF-1.4 smoke %s %s\n' "$RUN_ID" "$RANDOM$RANDOM" >"$1"
}

# request_upload FILE [MIME]: asks for an upload ticket for FILE.
# Sets STATUS and BODY like request().
request_upload() {
        local file=$1 mime=${2-application/pdf} size sum
        size="$(stat -c %s "$file")"
        sum="$(sha256sum "$file" | cut -d' ' -f1)"

        request POST "$V1/documents/uploads" \
                "{\"mime_type\":\"$mime\",\"file_size_bytes\":$size,\"checksum_sha256\":\"$sum\"}"
}

# put_file FILE [CONTENT_TYPE]: uploads FILE to the URL of the ticket held in
# BODY, sending the signed headers. CONTENT_TYPE replaces the signed one, to
# simulate tampering. Sets UPLOAD_STATUS; leaves STATUS and BODY untouched.
put_file() {
        local file=$1 override=${2-} url line
        local headers=()

        url="$(jq -r '.upload_url' <<<"$BODY")"

        while IFS= read -r line; do
                headers+=(-H "$line")
        done < <(jq -r --arg ct "$override" \
                '.headers | to_entries[] | select($ct == "" or .key != "Content-Type") | "\(.key): \(.value)"' \
                <<<"$BODY")

        if [[ -n "$override" ]]; then
                headers+=(-H "Content-Type: $override")
        fi

        if ! UPLOAD_STATUS="$(curl -sS -o /dev/null -w '%{http_code}' -X PUT \
                "${headers[@]}" --data-binary @"$file" "$url")"; then
                UPLOAD_STATUS="000"
        fi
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
section "Upload ticket and file upload"

PDF_FILE="$WORK_DIR/invoice.pdf"
new_pdf "$PDF_FILE"
PDF_SIZE="$(stat -c %s "$PDF_FILE")"
PDF_SHA="$(sha256sum "$PDF_FILE" | cut -d' ' -f1)"
PDF_SHA_UPPER="${PDF_SHA^^}"

request_upload "$PDF_FILE"
[[ "$STATUS" == "201" ]] || fatal "could not get an upload ticket (is S3 configured and reachable?)"
expect_jq "ticket has a server-generated key" \
        '.storage_key | test("^documents/[0-9a-f-]{36}$")'
expect_jq "ticket is a PUT to a presigned URL" \
        '.method == "PUT" and (.upload_url | startswith("http"))'
DOC1_KEY="$(jq -r '.storage_key' <<<"$BODY")"

put_file "$PDF_FILE"
[[ "$UPLOAD_STATUS" == "200" ]] || fatal "upload to object storage failed (HTTP $UPLOAD_STATUS)"
ok "file uploaded with the presigned URL (HTTP 200)"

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
        \"file_size_bytes\": $PDF_SIZE,
        \"storage_key\": \"$DOC1_KEY\",
        \"checksum_sha256\": \"$PDF_SHA_UPPER\",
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
        ".checksum_sha256 == \"$PDF_SHA\""
expect_jq "associations are returned" \
	".purchase_ids == [$PURCHASE_ID] and .vehicle_ids == [$VEHICLE_ID]"
expect_jq "issue date keeps its calendar day (no timezone shift)" \
	'.issue_date | startswith("2026-11-25")'
expect_jq "expiration date keeps its calendar day (no timezone shift)" \
	'.expiration_date | startswith("2027-11-25")'
expect_jq "file size is preserved" ".file_size_bytes == $PDF_SIZE"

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
section "File storage rules"

create_with_key() { # KEY [EXTRA_JSON_FIELDS]
        request POST "$V1/documents" "{
                \"document_type\": \"Invoice\", \"title\": \"Smoke file\",
                \"purchase_ids\": [$PURCHASE_ID], \"storage_key\": \"$1\"${2:+, $2}
        }"
}

# 1. A key whose file was never uploaded
FILE2="$WORK_DIR/second.pdf"; new_pdf "$FILE2"
request_upload "$FILE2"
KEY2="$(jq -r '.storage_key' <<<"$BODY")"
TICKET2="$BODY"

create_with_key "$KEY2"
expect_status "create before uploading the file" 422
expect_jq "public message" '.error == "file has not been uploaded"'

# 2. Declared size differs from the stored file
BODY="$TICKET2"; put_file "$FILE2"
[[ "$UPLOAD_STATUS" == "200" ]] || fatal "second upload failed (HTTP $UPLOAD_STATUS)"
create_with_key "$KEY2" "\"file_size_bytes\": $(( $(stat -c %s "$FILE2") + 1 ))"
expect_status "declared size does not match the stored file" 422
expect_jq "public message" '.error == "uploaded file does not match the declared metadata"'

# 3. Metadata omitted: size, checksum and MIME type come from the stored object
create_with_key "$KEY2"
expect_status "create with only the storage key" 201
expect_jq "size, checksum and MIME type are filled from storage" \
        ".file_size_bytes == $(stat -c %s "$FILE2") and (.checksum_sha256 | length == 64) and .mime_type == \"application/pdf\""

# 4. The same key cannot back two documents
create_with_key "$DOC1_KEY"
expect_status "reusing a storage key" 409
expect_jq "public message" '.error == "storage key is already linked to a document"'

# 5. Keys not issued by the API
create_with_key "smoke/$RUN_ID/arbitrary.pdf"
expect_status "key not issued by the API" 400

create_with_key "documents/00000000-0000-4000-8000-000000000000"
expect_status "well-formed key that was never uploaded" 422

# 6. Upload requests
request_upload "$PDF_FILE" "text/html"
expect_status "disallowed MIME type in the upload request" 400

request POST "$V1/documents/uploads" \
        "{\"mime_type\":\"application/pdf\",\"file_size_bytes\":0,\"checksum_sha256\":\"$PDF_SHA\"}"
expect_status "zero-byte upload request" 400

request POST "$V1/documents/uploads" \
        "{\"mime_type\":\"application/pdf\",\"file_size_bytes\":$((50 * 1024 * 1024 + 1)),\"checksum_sha256\":\"$PDF_SHA\"}"
expect_status "upload request above the size limit" 400

# 7. Tampering with the presigned upload. Storage may reject the PUT (AWS does
#    for both cases); when it accepts, the API must still refuse the document.
FILE3="$WORK_DIR/third.pdf"; new_pdf "$FILE3"
FILE3_BAD="$WORK_DIR/third.bad"; head -c "$(stat -c %s "$FILE3")" /dev/urandom >"$FILE3_BAD"
request_upload "$FILE3"
KEY3="$(jq -r '.storage_key' <<<"$BODY")"
put_file "$FILE3_BAD"
if [[ "$UPLOAD_STATUS" == 2* ]]; then
        bad "storage accepted different content for a signed checksum (HTTP $UPLOAD_STATUS)"
else
        ok "storage rejects different content for a signed checksum (HTTP $UPLOAD_STATUS)"
fi

FILE4="$WORK_DIR/fourth.pdf"; new_pdf "$FILE4"
request_upload "$FILE4"
KEY4="$(jq -r '.storage_key' <<<"$BODY")"
put_file "$FILE4" "text/html"
if [[ "$UPLOAD_STATUS" == 2* ]]; then
        # Known Floci behavior: the signed Content-Type is not enforced.
        create_with_key "$KEY4"
        expect_status "API rejects an object stored with a different content type" 422
else
        ok "storage rejects a different signed content type (HTTP $UPLOAD_STATUS)"
fi

# 8. Download
request GET "$V1/documents/$DOC1_ID/download"
expect_status "download URL for a document with a file" 200
DOWNLOAD_URL="$(jq -r '.download_url' <<<"$BODY")"
curl -sS -o "$WORK_DIR/downloaded.pdf" "$DOWNLOAD_URL"
if cmp -s "$PDF_FILE" "$WORK_DIR/downloaded.pdf"; then
        ok "downloaded bytes are identical to the uploaded file"
else
        bad "downloaded bytes differ from the uploaded file"
fi

if curl -sS -D - -o /dev/null "$BASE_URL$V1/documents/$DOC1_ID/download" |
        grep -qi '^cache-control: no-store'; then
        ok "download response is not cacheable"
else
        bad "download response lacks Cache-Control: no-store"
fi

if curl -sS -D - -o /dev/null "$DOWNLOAD_URL" |
        grep -qi '^content-disposition: attachment'; then
        ok "file is served as an attachment"
else
        bad "file is not served as an attachment"
fi

request GET "$V1/documents/$DOC2_ID/download"
expect_status "download of a document without a file" 404
expect_jq "public message" '.error == "document has no file"'

request GET "$V1/documents/$MISSING_ID/download"
expect_status "download of a document that does not exist" 404
expect_jq "public message" '.error == "document not found"'

request GET "$V1/documents/abc/download"
expect_status "non-numeric ID on download" 400

# ---------------------------------------------------------------------------
section "File storage rules"

create_with_key() { # KEY [EXTRA_JSON_FIELDS]
        request POST "$V1/documents" "{
                \"document_type\": \"Invoice\", \"title\": \"Smoke file\",
                \"purchase_ids\": [$PURCHASE_ID], \"storage_key\": \"$1\"${2:+, $2}
        }"
}

# 1. A key whose file was never uploaded
FILE2="$WORK_DIR/second.pdf"; new_pdf "$FILE2"
request_upload "$FILE2"
KEY2="$(jq -r '.storage_key' <<<"$BODY")"
TICKET2="$BODY"

create_with_key "$KEY2"
expect_status "create before uploading the file" 422
expect_jq "public message" '.error == "file has not been uploaded"'

# 2. Declared size differs from the stored file
BODY="$TICKET2"; put_file "$FILE2"
[[ "$UPLOAD_STATUS" == "200" ]] || fatal "second upload failed (HTTP $UPLOAD_STATUS)"
create_with_key "$KEY2" "\"file_size_bytes\": $(( $(stat -c %s "$FILE2") + 1 ))"
expect_status "declared size does not match the stored file" 422
expect_jq "public message" '.error == "uploaded file does not match the declared metadata"'

# 3. Metadata omitted: size, checksum and MIME type come from the stored object
create_with_key "$KEY2"
expect_status "create with only the storage key" 201
expect_jq "size, checksum and MIME type are filled from storage" \
        ".file_size_bytes == $(stat -c %s "$FILE2") and (.checksum_sha256 | length == 64) and .mime_type == \"application/pdf\""

# 4. The same key cannot back two documents
create_with_key "$DOC1_KEY"
expect_status "reusing a storage key" 409
expect_jq "public message" '.error == "storage key is already linked to a document"'

# 5. Keys not issued by the API
create_with_key "smoke/$RUN_ID/arbitrary.pdf"
expect_status "key not issued by the API" 400

create_with_key "documents/00000000-0000-4000-8000-000000000000"
expect_status "well-formed key that was never uploaded" 422

# 6. Upload requests
request_upload "$PDF_FILE" "text/html"
expect_status "disallowed MIME type in the upload request" 400

request POST "$V1/documents/uploads" \
        "{\"mime_type\":\"application/pdf\",\"file_size_bytes\":0,\"checksum_sha256\":\"$PDF_SHA\"}"
expect_status "zero-byte upload request" 400

request POST "$V1/documents/uploads" \
        "{\"mime_type\":\"application/pdf\",\"file_size_bytes\":$((50 * 1024 * 1024 + 1)),\"checksum_sha256\":\"$PDF_SHA\"}"
expect_status "upload request above the size limit" 400

# 7. Tampering with the presigned upload. Storage may reject the PUT (AWS does
#    for both cases); when it accepts, the API must still refuse the document.
FILE3="$WORK_DIR/third.pdf"; new_pdf "$FILE3"
FILE3_BAD="$WORK_DIR/third.bad"; head -c "$(stat -c %s "$FILE3")" /dev/urandom >"$FILE3_BAD"
request_upload "$FILE3"
KEY3="$(jq -r '.storage_key' <<<"$BODY")"
put_file "$FILE3_BAD"
if [[ "$UPLOAD_STATUS" == 2* ]]; then
        bad "storage accepted different content for a signed checksum (HTTP $UPLOAD_STATUS)"
else
        ok "storage rejects different content for a signed checksum (HTTP $UPLOAD_STATUS)"
fi

FILE4="$WORK_DIR/fourth.pdf"; new_pdf "$FILE4"
request_upload "$FILE4"
KEY4="$(jq -r '.storage_key' <<<"$BODY")"
put_file "$FILE4" "text/html"
if [[ "$UPLOAD_STATUS" == 2* ]]; then
        # Known Floci behavior: the signed Content-Type is not enforced.
        create_with_key "$KEY4"
        expect_status "API rejects an object stored with a different content type" 422
else
        ok "storage rejects a different signed content type (HTTP $UPLOAD_STATUS)"
fi

# 8. Download
request GET "$V1/documents/$DOC1_ID/download"
expect_status "download URL for a document with a file" 200
DOWNLOAD_URL="$(jq -r '.download_url' <<<"$BODY")"
curl -sS -o "$WORK_DIR/downloaded.pdf" "$DOWNLOAD_URL"
if cmp -s "$PDF_FILE" "$WORK_DIR/downloaded.pdf"; then
        ok "downloaded bytes are identical to the uploaded file"
else
        bad "downloaded bytes differ from the uploaded file"
fi

if curl -sS -D - -o /dev/null "$BASE_URL$V1/documents/$DOC1_ID/download" |
        grep -qi '^cache-control: no-store'; then
        ok "download response is not cacheable"
else
        bad "download response lacks Cache-Control: no-store"
fi

if curl -sS -D - -o /dev/null "$DOWNLOAD_URL" |
        grep -qi '^content-disposition: attachment'; then
        ok "file is served as an attachment"
else
        bad "file is not served as an attachment"
fi

request GET "$V1/documents/$DOC2_ID/download"
expect_status "download of a document without a file" 404
expect_jq "public message" '.error == "document has no file"'

request GET "$V1/documents/$MISSING_ID/download"
expect_status "download of a document that does not exist" 404
expect_jq "public message" '.error == "document not found"'

request GET "$V1/documents/abc/download"
expect_status "non-numeric ID on download" 400

# ---------------------------------------------------------------------------
printf '\n== Summary: %d passed, %d failed (run %s)\n' "$PASS" "$FAIL" "$RUN_ID"

if ((FAIL > 0)); then
	exit 1
fi