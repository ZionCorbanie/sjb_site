document.addEventListener("htmx:confirm", function(e) {
    if (!e.detail.question) return

    e.preventDefault()

    Swal.fire({
        title: "Doorgaan?",
        text: e.detail.question,
        confirmButtonText: "Verwijderen",
        confirmButtonColor: "#d33",
        showCancelButton: true,
        cancelButtonText: "Annuleren",
        cancelButtonColor: "#3085d6",
    }).then(function(result) {
        if (result.isConfirmed) {
            e.detail.issueRequest(true);
        }
    })
})

function hasExplicitErrorTarget(elt, status) {
    if (!elt || !elt.closest) return false

    var code = String(status || "")
    var attrs = ["hx-target-error", "hx-target-*", "hx-target-x", "hx-target-***", "hx-target-xxx"]

    if (code.length >= 3) {
        var two = code.substring(0, 2)
        var one = code.substring(0, 1)
        attrs.push(
            "hx-target-" + code,
            "hx-target-" + two + "*",
            "hx-target-" + two + "x",
            "hx-target-" + one + "*",
            "hx-target-" + one + "x",
            "hx-target-" + one + "**",
            "hx-target-" + one + "xx"
        )
    }

    var selector = attrs.map(function(attr) { return "[" + attr + "]" }).join(",")
    return Boolean(elt.closest(selector))
}

function plainResponseText(xhr) {
    var text = (xhr.responseText || "").trim()
    if (/<[a-z][\s\S]*>/i.test(text)) {
        var doc = new DOMParser().parseFromString(text, "text/html")
        return (doc.body.textContent || "").trim()
    }
    return text
}

document.addEventListener("htmx:beforeSwap", function(e) {
    if (!e.detail.isError) return

    var requestElt = e.detail.requestConfig && e.detail.requestConfig.elt
    if (hasExplicitErrorTarget(requestElt, e.detail.xhr.status)) return

    e.preventDefault();
    Swal.fire({
        icon: 'error',
        title: 'Oeps...',
        text: plainResponseText(e.detail.xhr),
    });
})

document.addEventListener("message", function(e){
    Swal.fire({
        icon: 'success',
        title: 'success',
        text: e.detail.value,
    });
});
