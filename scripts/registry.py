"""Minimal release transport for one Docker Hub repository. No redirects or write retries."""
import base64
import http.client
import json
import re
from urllib.parse import quote, urljoin, urlsplit

if __package__:
    from .artifacts import MEDIA, digest, require
else:
    from artifacts import MEDIA, digest, require

IMAGE = "nicxx2/diskbeacon"
OWNER, NAME = IMAGE.split("/")
RULE = r"^[0-9]+\.[0-9]+\.[0-9]+(-rc\.[1-9][0-9]*)?$"
HUB = "hub.docker.com"
AUTH = "auth.docker.io"
HOST = "registry-1.docker.io"
BASE = "/v2/" + IMAGE
INFO = "/v2/namespaces/" + OWNER + "/repositories/" + NAME
JSON = "application/json"
INDEX = MEDIA + "index.v1+json"
MANIFEST = MEDIA + "manifest.v1+json"


class RegistryFailure(ValueError):
    """Only fixed operation names, failure categories and numeric HTTP statuses."""


def exchange(operation, host, method, path, headers, body=None, *, accepted=(200,)):
    # Never include a path, Location, response body or exception text in CI logs.
    # A timeout on a write is ambiguous. Do not retry it here.
    try:
        result = request(host, method, path, headers, body)
    except TimeoutError:
        raise RegistryFailure(operation + " timed out") from None
    except (OSError, http.client.HTTPException):
        raise RegistryFailure(operation + " failed (connection error)") from None
    status = result[0]
    if type(status) is not int or not 100 <= status <= 599:
        raise RegistryFailure(operation + " returned an invalid response")
    if status not in accepted:
        raise RegistryFailure(f"{operation} failed (HTTP {status})")
    return result


def read_json(operation, host, method, path, headers, body=None):
    result = exchange(operation, host, method, path, headers, body)
    try:
        return payload(result)
    except ValueError:
        raise RegistryFailure(operation + " returned an invalid response") from None


def token_field(page, key, operation):
    value = page.get(key)
    if not isinstance(value, str) or not re.fullmatch(r"[!-~]+", value):
        raise RegistryFailure(operation + " returned an invalid response")
    return value


def request(host, method, path, headers, body=None):
    # Direct TLS only. In particular never forward credentials to a Location host.
    require(host in (HUB, AUTH, HOST) and path.startswith("/") and not path.startswith("//"),
            "Unexpected endpoint")
    conn = http.client.HTTPSConnection(host, timeout=45)
    try:
        conn.request(method, path, body=body, headers=headers)
        response = conn.getresponse()
        data = response.read(2**20+1)
        require(len(data) <= 2**20, "Oversized registry response")
        return response.status, response.headers, data
    finally:
        conn.close()


def decode(data):
    def unique(pairs):
        obj = dict(pairs)
        require(len(obj) == len(pairs), "Ambiguous registry response")
        return obj

    page = json.loads(data, object_pairs_hook=unique)
    require(isinstance(page, dict), "Invalid registry response")
    return page


def payload(result):
    status, _, data = result
    require(status == 200, "Registry metadata request failed")
    page = decode(data)
    require("errors" not in page, "Unexpected registry error")
    return page


def upload_path(location):
    require(isinstance(location, str) and location and not re.search(r"[\s\\#]", location),
            "Invalid upload location")
    dest = urlsplit(urljoin("https://" + HOST + BASE + "/blobs/uploads/", location))
    require(dest.scheme == "https" and dest.netloc == HOST and
            re.fullmatch(BASE + r"/blobs/uploads/[a-zA-Z0-9_-]+", dest.path)
            and "%" not in dest.query.split("=")[0] and
            all(part.split("=")[0] == "_state" for part in dest.query.split("&") if part),
            "Untrusted upload location")
    return dest.path + "?" + (dest.query + "&" if dest.query else "")


class Registry:
    def __init__(self, credential):
        require(bool(credential), "Missing protected credential")
        require(re.fullmatch(r"[!-~]+", credential), "Invalid protected credential format")
        # Both endpoints sign in as the organization. A personal token needs its
        # individual Docker ID. Only Docker can verify an actual credential.
        require(not credential.startswith("dckr_pat_"), "Use a Docker organization access token for nicxx2")
        hub = read_json("Docker Hub authentication", HUB, "POST", "/v2/auth/token",
                        {"Content-Type": JSON}, json.dumps(dict(identifier=OWNER, secret=credential)).encode())
        self.hub = token_field(hub, "access_token", "Docker Hub authentication")
        basic = base64.b64encode((OWNER + ":" + credential).encode()).decode()
        auth = read_json("Registry authentication", AUTH, "GET", "/token?service=registry.docker.io&scope=" +
                         quote("repository:" + IMAGE + ":pull,push", safe=""),
                         {"Authorization": "Basic " + basic})
        self.bearer = token_field(auth, "token", "Registry authentication")
        self.empty = False

    def metadata(self, suffix=""):
        operation = "Docker Hub tag lookup" if suffix else "Docker Hub policy lookup"
        return read_json(operation, HUB, "GET", INFO + suffix, {"Authorization": "Bearer " + self.hub})

    def check_policy(self):
        repo = self.metadata()
        policy = repo.get("immutable_tags_settings")
        require(repo.get("name") == NAME and repo.get("namespace") == OWNER and repo.get("is_private") is False
                and isinstance(policy, dict) and policy.get("enabled") is True and policy.get("rules") == [RULE],
                "Repository or tag protection differs from the reviewed policy")

    def call(self, method, resource, body=None, media=None, *, operation, accepted):
        headers = {"Authorization": "Bearer " + self.bearer, "Accept": INDEX + ", " + MANIFEST}
        if media:
            headers["Content-Type"] = media
        return exchange(operation, HOST, method, BASE + resource, headers, body, accepted=accepted)

    def confirm_empty(self):
        page = self.metadata("/tags?page_size=1")
        require(type(page["count"]) is int and page["count"] == 0 and
                page["results"] == [] and page["next"] is None, "Ambiguous empty repository")
        self.empty = True

    def tags(self):
        self.empty = False
        tags = set()
        cursor = ""
        for _ in range(100):
            result = self.call("GET", "/tags/list?n=100" + cursor,
                               operation="Registry tag listing", accepted=(200, 404))
            status, headers, data = result
            if status == 404 and not cursor and missing(data, {"NAME_UNKNOWN"}):
                # Before its first push an existing Hub repository may have no registry name.
                self.confirm_empty()
                return tags
            page = payload(result)
            batch = page["tags"]
            if batch is None and not cursor:
                batch = []
            require(page["name"] == IMAGE and isinstance(batch, list) and all(
                isinstance(t, str) and re.fullmatch(r"[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}", t)
                for t in batch) and len(batch) == len(set(batch)) and not tags.intersection(batch),
                "Inconsistent registry tag list")
            tags.update(batch)
            if not headers.get("Link") and len(batch) < 100:
                if not tags:
                    self.confirm_empty()
                return tags
            require(batch and (not headers.get("Link") or 'rel="next"' in headers["Link"]),
                    "Unexpected registry pagination")
            # Construct the next request at our known origin. Never follow a server URL.
            cursor = "&last=" + batch[-1]
        raise ValueError("Too many registry pages")

    def resolve(self, tag):
        status, headers, data = self.call("GET", "/manifests/" + tag,
                                          operation="Manifest lookup", accepted=(200, 404))
        allowed = {"MANIFEST_UNKNOWN"}
        if self.empty:
            allowed.add("NAME_UNKNOWN")
        if status == 404 and missing(data, allowed):
            return None
        require(status == 200 and headers.get("Docker-Content-Digest") == digest(data),
                "Cannot verify registry manifest")
        return digest(data)

    def blob(self, d, data):
        resource = "/blobs/" + d
        status, headers, _ = self.call("HEAD", resource, operation="Blob lookup", accepted=(200, 404))
        if status == 404:
            code, response, _ = self.call("POST", "/blobs/uploads/", b"",
                                          operation="Blob upload start", accepted=(202,))
            require(code == 202, "Blob upload refused")
            path = upload_path(response.get("Location"))
            code, returned, _ = self.call("PUT", path[len(BASE):] + "digest=" + d, data,
                                          "application/octet-stream", operation="Blob upload", accepted=(201,))
            require(code == 201 and returned.get("Docker-Content-Digest") == d,
                    "Unconfirmed blob upload")
            status, headers, _ = self.call("HEAD", resource, operation="Blob verification", accepted=(200,))
        require(status == 200 and headers.get("Docker-Content-Digest") == d,
                "Cannot verify registry blob")

    def put(self, ref, data, kind):
        operation = "Index upload" if kind == INDEX else "Platform manifest upload"
        status, headers, _ = self.call("PUT", "/manifests/" + ref, data, kind,
                                       operation=operation, accepted=(201,))
        require(status == 201 and headers.get("Docker-Content-Digest") == digest(data),
                "Unconfirmed manifest upload")


def missing(data, allowed):
    errors = decode(data).get("errors")
    return (isinstance(errors, list) and len(errors) == 1 and isinstance(errors[0], dict)
            and errors[0].get("code") in allowed)
