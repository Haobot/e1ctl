import QtQuick 2.2

// Discovery page rendered by the pen's stock qmlscene on the linuxfb backend.
// It polls the loopback backend (discover-arm64 serve) and offers a per-host
// Sync button. Closing the page (X button, or tapping empty background) makes
// launch.sh hand the framebuffer back to the recorder UI.

Rectangle {
    id: page
    width: 320
    height: 320
    color: "#1d2b53"

    property string backend: "http://127.0.0.1:8768"
    property string bannerText: "starting…"
    property string statusText: ""
    property string errorMessage: ""

    // Mirrors hostModel (index-aligned) so we never need ListModel.get(),
    // which is unavailable on the older QtQuick shipped with the pen.
    property var entries: []
    // job key -> { state, error }, survives a /hosts refresh.
    property var jobInfo: ({})
    // job key -> Timer, one poller per active job.
    property var jobTimers: ({})

    ListModel { id: hostModel }

    Component {
        id: jobTimerComponent
        Timer {
            interval: 2000
            repeat: true
        }
    }

    Timer {
        id: hostsTimer
        interval: 3000
        repeat: true
        onTriggered: fetchHosts()
    }

    function hostKey(h) {
        return (h.instance || "") + "/" + (h.addr || "") + ":" + (h.port || 0);
    }

    function versionOf(h) {
        if (h.txt) {
            var tv = h.txt.version;
            if (tv !== undefined && tv !== null && tv !== "") return String(tv);
        }
        if (h.health) {
            var hv = h.health.version;
            if (hv !== undefined && hv !== null && hv !== "") return String(hv);
        }
        return "";
    }

    function healthText(h) {
        if (!h.health) return "health unknown";
        if (h.health.ok) return "health ok";
        var he = h.health.error;
        if (he === undefined || he === null) he = h.health.message;
        return (he === undefined || he === null || he === "")
            ? "health failed" : ("health failed: " + String(he));
    }

    function entryIndex(key) {
        for (var i = 0; i < entries.length; i++) {
            if (entries[i].key === key) return i;
        }
        return -1;
    }

    function showError(message) {
        errorMessage = String(message);
    }

    // Minimal XMLHttpRequest wrapper. The callback receives
    // (httpOk, status, parsedObjectOrNull, rawResponseText).
    function request(method, path, body, callback) {
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function () {
            if (xhr.readyState !== 4) return;
            var raw = xhr.responseText || "";
            var obj = null;
            try {
                obj = JSON.parse(raw);
            } catch (e) {
                obj = null;
            }
            callback(xhr.status >= 200 && xhr.status < 300, xhr.status, obj, raw);
        };
        xhr.open(method, backend + path);
        xhr.setRequestHeader("Content-Type", "application/json");
        if (body === null || body === undefined) xhr.send();
        else xhr.send(body);
    }

    function fetchHosts() {
        request("GET", "/hosts", null, function (ok, status, obj, raw) {
            if (!ok || !obj) {
                showError("GET /hosts failed (" + status + "): " + raw);
                statusText = "browse failed";
                hostModel.clear();
                entries = [];
                return;
            }

            var wifi = obj.wifi || {};
            var up = (wifi.up === true);
            if (!up) {
                bannerText = "Wi-Fi is not associated";
                statusText = "";
                hostModel.clear();
                entries = [];
                return;
            }

            var addrs = wifi.addrs || [];
            bannerText = "Wi-Fi: " + (addrs.join(", ") || "associated");

            var hosts = obj.hosts || [];
            hostModel.clear();
            entries = [];

            if (hosts.length === 0) {
                statusText = "no e1ctl hosts found";
                return;
            }

            var service = obj.service || "_e1ctl._tcp";
            statusText = hosts.length + (hosts.length === 1 ? " host" : " hosts")
                + " · " + service;

            for (var i = 0; i < hosts.length; i++) {
                var h = hosts[i];
                var key = hostKey(h);
                var saved = jobInfo[key] || {};
                var entry = {
                    key: key,
                    instance: h.instance || "(unnamed)",
                    version: versionOf(h),
                    hostName: h.host || "",
                    addr: h.addr || "",
                    port: h.port || 0,
                    health: healthText(h),
                    healthOk: h.health ? (h.health.ok ? true : false) : false,
                    jobState: saved.state || "",
                    jobError: saved.error || "",
                    busy: false
                };
                entries.push(entry);
                hostModel.append({
                    instance: entry.instance,
                    version: entry.version,
                    hostName: entry.hostName,
                    addr: entry.addr,
                    port: entry.port,
                    health: entry.health,
                    healthOk: entry.healthOk,
                    jobState: entry.jobState,
                    jobError: entry.jobError,
                    busy: false
                });
            }
        });
    }

    function stopJobPoll(key) {
        var t = jobTimers[key];
        if (t) {
            t.stop();
            t.destroy();
            jobTimers[key] = null;
        }
    }

    function pollJob(key, jobId) {
        var index = entryIndex(key);
        if (index < 0) {
            stopJobPoll(key);
            return;
        }
        request("GET", "/jobs/" + encodeURIComponent(jobId), null,
            function (ok, status, obj, raw) {
                var i = entryIndex(key);
                if (i < 0) {
                    stopJobPoll(key);
                    return;
                }
                if (!ok || !obj) {
                    var msg = "GET /jobs/" + jobId + " failed (" + status + "): " + raw;
                    jobInfo[key] = { state: "error", error: msg };
                    hostModel.setProperty(i, "jobState", "error");
                    hostModel.setProperty(i, "jobError", msg);
                    showError(msg);
                    stopJobPoll(key);
                    return;
                }
                var err = (obj.error !== undefined) ? obj.error
                    : ((obj.Error !== undefined) ? obj.Error : "");
                if (err !== "" && err !== null && err !== undefined) {
                    var text = String(err);
                    jobInfo[key] = { state: "failed", error: text };
                    hostModel.setProperty(i, "jobState", "failed");
                    hostModel.setProperty(i, "jobError", text);
                    showError(text);
                    stopJobPoll(key);
                    return;
                }
                var state = (obj.state !== undefined) ? String(obj.state)
                    : ((obj.State !== undefined) ? String(obj.State) : "");
                if (state === "") {
                    var unknown = "job state not reported: " + raw;
                    jobInfo[key] = { state: "unknown", error: unknown };
                    hostModel.setProperty(i, "jobState", "unknown");
                    hostModel.setProperty(i, "jobError", unknown);
                    showError(unknown);
                    stopJobPoll(key);
                    return;
                }
                jobInfo[key] = { state: state, error: "" };
                hostModel.setProperty(i, "jobState", state);
                hostModel.setProperty(i, "jobError", "");
                // "running" keeps polling; anything else is terminal for us.
                if (state !== "running") stopJobPoll(key);
            });
    }

    function startJobPoll(key, jobId) {
        stopJobPoll(key);
        var t = jobTimerComponent.createObject(page);
        t.interval = 2000;
        t.repeat = true;
        t.triggered.connect(function () { pollJob(key, jobId); });
        t.start();
        jobTimers[key] = t;
    }

    function startSync(index) {
        var entry = entries[index];
        if (!entry || entry.busy) return;
        entry.busy = true;
        hostModel.setProperty(index, "busy", true);
        hostModel.setProperty(index, "jobState", "starting");
        hostModel.setProperty(index, "jobError", "");

        request("POST", "/sync", JSON.stringify({ index: index }),
            function (ok, status, obj, raw) {
                var i = entryIndex(entry.key);
                if (i < 0) {
                    stopJobPoll(entry.key);
                    return;
                }
                hostModel.setProperty(i, "busy", false);
                entry.busy = false;

                if (!ok || !obj) {
                    var fail = "POST /sync failed (" + status + "): " + raw;
                    jobInfo[entry.key] = { state: "error", error: fail };
                    hostModel.setProperty(i, "jobState", "error");
                    hostModel.setProperty(i, "jobError", fail);
                    showError(fail);
                    return;
                }

                var err = (obj.error !== undefined) ? obj.error
                    : ((obj.Error !== undefined) ? obj.Error : "");
                if (err !== "" && err !== null && err !== undefined) {
                    var text = String(err);
                    jobInfo[entry.key] = { state: "failed", error: text };
                    hostModel.setProperty(i, "jobState", "failed");
                    hostModel.setProperty(i, "jobError", text);
                    showError(text);
                    return;
                }

                var jobId = (obj.job !== undefined) ? String(obj.job)
                    : ((obj.Job !== undefined) ? String(obj.Job) : "");
                if (jobId === "") {
                    var nojob = "sync returned no job id: " + raw;
                    jobInfo[entry.key] = { state: "error", error: nojob };
                    hostModel.setProperty(i, "jobState", "error");
                    hostModel.setProperty(i, "jobError", nojob);
                    showError(nojob);
                    return;
                }

                var state = (obj.state !== undefined) ? String(obj.state)
                    : ((obj.State !== undefined) ? String(obj.State) : "running");
                jobInfo[entry.key] = { state: state, error: "" };
                hostModel.setProperty(i, "jobState", state);
                hostModel.setProperty(i, "jobError", "");
                if (state === "running") {
                    startJobPoll(entry.key, jobId);
                } else {
                    stopJobPoll(entry.key);
                }
            });
    }

    Component.onCompleted: {
        fetchHosts();
        hostsTimer.start();
    }

    // Tapping any area not claimed by a button or the list closes the app.
    MouseArea {
        anchors.fill: parent
        onClicked: Qt.quit()
    }

    Column {
        id: header
        anchors.top: parent.top
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.margins: 8
        width: parent.width - 16
        spacing: 4

        Row {
            width: parent.width
            Text {
                text: "e1ctl discovery"
                color: "white"
                font.pixelSize: 18
                font.bold: true
                width: parent.width - 40
                elide: Text.ElideRight
            }
            Rectangle {
                width: 32
                height: 32
                radius: 4
                color: closeMouse.pressed ? "#3a5a8c" : "#24355c"
                border.color: "#5a7bb5"
                Text {
                    anchors.centerIn: parent
                    text: "X"
                    color: "white"
                    font.pixelSize: 16
                    font.bold: true
                }
                MouseArea {
                    id: closeMouse
                    anchors.fill: parent
                    onClicked: Qt.quit()
                }
            }
        }

        Text {
            text: bannerText
            color: "#9ad1d4"
            font.pixelSize: 13
            width: parent.width
            wrapMode: Text.WordWrap
        }
        Text {
            text: statusText
            color: "#c6d4f0"
            font.pixelSize: 12
            width: parent.width
            wrapMode: Text.WordWrap
        }
        Text {
            visible: errorMessage !== ""
            text: errorMessage
            color: "#ff9a9a"
            font.pixelSize: 12
            width: parent.width
            wrapMode: Text.WordWrap
        }
    }

    ListView {
        id: hostList
        anchors.top: header.bottom
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: footer.top
        anchors.margins: 4
        clip: true
        spacing: 4
        model: hostModel
        delegate: Rectangle {
            width: hostList.width
            height: 74
            color: "#24355c"
            radius: 3
            border.color: "#3a5a8c"

            Column {
                anchors.left: parent.left
                anchors.leftMargin: 8
                anchors.right: syncButton.left
                anchors.rightMargin: 6
                anchors.verticalCenter: parent.verticalCenter
                spacing: 1
                Text {
                    text: instance + (version ? ("  ·  " + version) : "")
                    color: "white"
                    font.pixelSize: 14
                    font.bold: true
                    width: parent.width
                    elide: Text.ElideRight
                }
                Text {
                    text: hostName + "  " + addr + ":" + port
                    color: "#c6d4f0"
                    font.pixelSize: 12
                    width: parent.width
                    elide: Text.ElideRight
                }
                Text {
                    text: health
                    color: healthOk ? "#7fd6a2" : "#ffb27f"
                    font.pixelSize: 11
                    width: parent.width
                    elide: Text.ElideRight
                }
                Text {
                    text: (jobState !== "" ? "sync: " + jobState : "")
                        + (jobError !== ""
                            ? ((jobState !== "" ? " — " : "") + jobError) : "")
                    color: (jobState === "failed" || jobState === "error")
                        ? "#ff9a9a" : "#9ad1d4"
                    font.pixelSize: 11
                    width: parent.width
                    elide: Text.ElideRight
                }
            }

            Rectangle {
                id: syncButton
                anchors.right: parent.right
                anchors.rightMargin: 8
                anchors.verticalCenter: parent.verticalCenter
                width: 68
                height: 34
                radius: 4
                color: syncMouse.pressed ? "#3a5a8c" : "#2f4a7d"
                border.color: "#5a7bb5"
                opacity: busy ? 0.5 : 1.0
                Text {
                    anchors.centerIn: parent
                    text: busy ? "..." : "Sync"
                    color: "white"
                    font.pixelSize: 14
                    font.bold: true
                }
                MouseArea {
                    id: syncMouse
                    anchors.fill: parent
                    enabled: !busy
                    onClicked: startSync(index)
                }
            }
        }
    }

    Text {
        id: footer
        anchors.bottom: parent.bottom
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.bottomMargin: 4
        text: "tap X or empty area to close"
        color: "#7a8db5"
        font.pixelSize: 11
    }
}
