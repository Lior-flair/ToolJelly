"""Executed once on the SSH host. Only non-secret release metadata goes to stdout."""
import base64
import http.client
import json
import os
import socket
import subprocess
import sys
import time
import urllib.parse
import uuid

request = json.loads(base64.b64decode(sys.argv[1]))
result = {"stage": "target", "ok": False}
target = request["target"]
compose = request["runtime"] == "compose"
project = request["project"]
cli = ["compose", "-f", request["file"]]
if project:
    cli += ["-p", project]


def docker(*args, data=None, timeout=45):
    return subprocess.run(["docker", *args], input=data, stdout=subprocess.PIPE,
                          stderr=subprocess.PIPE, timeout=timeout, check=True).stdout.decode().strip()


def inspect(kind, ref):
    return json.loads(docker(kind, "inspect", ref))[0]


def require(condition):
    if not condition:
        raise RuntimeError()


def current():
    ref = docker(*cli, "ps", "-q", target) if compose else target
    require(ref and len(ref.splitlines()) == 1)
    obj = inspect("container", ref)
    labels = obj["Config"].get("Labels") or {}
    if compose:
        require(labels.get("com.docker.compose.service") == target)
        require(not project or labels.get("com.docker.compose.project") == project)
        files = labels.get("com.docker.compose.project.config_files", "").split(",")
        require(os.path.realpath(files[0]) == os.path.realpath(request["file"]))
        require(all(f in ("-", "") for f in files[1:]))
    else:
        require(obj["Name"] == "/" + target and not labels.get("com.docker.compose.project"))
    return obj


def http_ready():
    if not request["url"]:
        return True
    url = urllib.parse.urlsplit(request["url"])
    conn = http.client.HTTPConnection("127.0.0.1", url.port, timeout=2)
    try:
        conn.request("GET", url.path or "/")
        return 200 <= conn.getresponse().status < 300
    except (OSError, http.client.HTTPException):
        return False
    finally:
        conn.close()


def verify(image, restored_id=None):
    obj = current()
    require(obj["Image"] == image)
    identity = obj["Id"]
    if restored_id:
        require(identity == restored_id)
    started = obj["State"]["StartedAt"]
    ready_since = None
    deadline = time.monotonic() + 30
    while True:
        state = obj["State"]
        require(state["Status"] == "running" and state["StartedAt"] == started)
        require(obj["RestartCount"] == 0 or restored_id)
        health = state.get("Health", {}).get("Status", "healthy")
        ready = health == "healthy" and http_ready()
        now = time.monotonic()
        if ready:
            if ready_since is None:
                ready_since = now
            if now - ready_since >= request["seconds"]:
                final = current()
                require(final["Id"] == identity and final["State"]["StartedAt"] == started
                        and final["State"]["Status"] == "running")
                require(final["State"].get("Health", {}).get("Status", "healthy") == "healthy")
                return
        else:
            require(health != "unhealthy" and ready_since is None and now < deadline)
        time.sleep(1)
        obj = inspect("container", identity)


def compose_up(image):
    # The second file is an in-memory override. Never rewrite the user's YAML.
    override = {"services": {target: {"image": image}}}
    docker(*cli, "-f", "-", "up", "-d", "--no-deps", "--force-recreate",
           "--no-build", "--pull", "never", target, data=json.dumps(override).encode(), timeout=90)


def create_candidate(old, image, name):
    # Reuse Docker's structured create options instead of composing shell arguments.
    host = old["HostConfig"]
    require(not host["AutoRemove"] and not host.get("VolumesFrom") and not host.get("Links"))
    require(not host["NetworkMode"].startswith("container:"))
    networks = old["NetworkSettings"]["Networks"]
    require(len(networks) <= 1)
    config = old["Config"].copy()
    defaults = inspect("image", old["Image"])["Config"]
    # Inherit new image defaults while carrying over operator overrides.
    for key in ("Cmd", "Entrypoint", "Healthcheck", "User", "WorkingDir", "StopSignal",
                "StopTimeout", "Shell", "ExposedPorts", "Volumes"):
        if config.get(key) == defaults.get(key):
            config.pop(key, None)
    config["Env"] = [v for v in config.get("Env") or [] if v not in (defaults.get("Env") or [])]
    config["Labels"] = {k: v for k, v in (config.get("Labels") or {}).items()
                        if (defaults.get("Labels") or {}).get(k) != v}
    if config.get("Hostname") == old["Id"][:12]:
        config.pop("Hostname")
    # Pin dynamic host ports and anonymous volumes to their existing assignments.
    host["PortBindings"] = {k: v for k, v in old["NetworkSettings"]["Ports"].items() if v}
    host["PublishAllPorts"] = False
    binds = host.get("Binds") or []
    for mount in old["Mounts"]:
        if mount["Type"] != "volume":
            continue
        dest = mount["Destination"]
        configured = next((m for m in host.get("Mounts") or [] if m.get("Target") == dest), None)
        if configured:
            configured["Source"] = mount["Name"]
            continue
        if not any(len(b.split(":")) > 1 and b.split(":")[1] == dest for b in binds):
            binds = [b for b in binds if b != dest]
            binds.append(mount["Name"] + ":" + dest + (":rw" if mount["RW"] else ":ro"))
    host["Binds"] = binds
    config.update(Image=image, HostConfig=host)
    for network, endpoint in networks.items():
        require(not endpoint.get("IPAMConfig"))
        if network not in ("bridge", "none", "host"):
            config["NetworkingConfig"] = {"EndpointsConfig": {network: {"Aliases": endpoint.get("Aliases")}}}
    endpoint = os.environ.get("DOCKER_HOST") or docker("context", "inspect", "--format",
                                                        "{{.Endpoints.docker.Host}}")
    require(endpoint.startswith("unix://"))
    version = docker("version", "--format", "{{.Server.APIVersion}}")
    conn = http.client.HTTPConnection("localhost", timeout=30)
    conn.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    conn.sock.settimeout(30)
    try:
        conn.sock.connect(endpoint[7:])
        conn.request("POST", "/v" + version + "/containers/create?name=" + name,
                     json.dumps(config).encode(), {"Content-Type": "application/json"})
        response = conn.getresponse()
        require(response.status == 201)
        return json.loads(response.read())["Id"]
    finally:
        conn.close()


def pin(image):
    tag = "tooljelly-snapshot:" + image.split(":")[1]
    docker("image", "tag", image, tag)
    require(inspect("image", tag)["Id"] == image)
    return tag


def deploy():
    old = current()
    require(old["State"]["Status"] == "running")
    previous = old["Image"]
    result["previous"] = previous
    result["stage"] = "image"
    ref = request["image"]
    if request["pull"]:
        docker("pull", ref, timeout=150)
    image = inspect("image", ref)["Id"]
    result["image"] = image
    result["stage"] = "snapshot"
    backup = pin(previous)
    if compose and ref.startswith("sha256:"):
        ref = pin(image)
    result["stage"] = "prepare"
    require(current()["Id"] == old["Id"])
    suffix = uuid.uuid4().hex
    if not compose:
        candidate = create_candidate(old, image, "tj-next-" + suffix)
    result["stage"] = "switch"
    try:
        if compose:
            compose_up(ref)
        else:
            docker("stop", old["Id"])
            docker("rename", old["Id"], "tj-old-" + suffix)
            docker("rename", candidate, target)
            docker("start", candidate)
        result["stage"] = "health"
        verify(image)
    except Exception:
        result["recovery"] = "unverified"
        if compose:
            compose_up(backup)
            verify(previous)
        else:
            docker("rm", "-f", candidate)
            prior = inspect("container", old["Id"])
            if prior["Name"] != "/" + target:
                docker("rename", old["Id"], target)
            if not prior["State"]["Running"]:
                docker("start", old["Id"])
            verify(previous, old["Id"])
        result["recovery"] = "restored"
        return
    result["ok"] = True
    if not compose:
        # A failed cleanup must not invalidate an already verified release.
        docker("rm", old["Id"])


try:
    deploy()
except Exception:
    # Never return inspect output, Compose interpolation, or registry credentials.
    pass
print(json.dumps(result))

