.pragma library

function urlHostname(urlStr) {
    if (!urlStr) {
        return ""
    }
    var s = urlStr.trim()
    if (s === "") {
        return ""
    }
    var withScheme = /^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(s) ? s : "https://" + s
    var match = withScheme.match(/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\/(?:[^@\/?#]+@)?(\[[^\]]+\]|[^:\/?#]+)/)
    if (match && match[1]) {
        return match[1].replace(/^www\./i, "")
    }
    return ""
}

function isHttpUrl(urlStr) {
    if (!urlStr) {
        return false
    }
    var trimmed = urlStr.trim().toLowerCase()
    return trimmed.indexOf("http://") === 0 || trimmed.indexOf("https://") === 0
}

function entryInitials(title) {
    var cleaned = (title || "").trim()
    if (cleaned === "") {
        return "?"
    }
    var parts = cleaned.split(/[\s\-_./]+/).filter(function(p) { return p.length > 0 })
    if (parts.length >= 2) {
        return (parts[0].charAt(0) + parts[1].charAt(0)).toUpperCase()
    }
    return cleaned.charAt(0).toUpperCase()
}

function avatarHue(seed) {
    var str = (seed || "").toLowerCase()
    var hash = 5381
    for (var i = 0; i < str.length; ++i) {
        hash = ((hash << 5) + hash + str.charCodeAt(i)) & 0x7fffffff
    }
    // Curated hues evenly spaced around the wheel for pleasant contrast
    var hues = [0.58, 0.48, 0.39, 0.08, 0.96, 0.78, 0.65, 0.53, 0.03, 0.85]
    return hues[hash % hues.length]
}
