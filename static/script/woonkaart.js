(function () {
  "use strict";

  var DEFAULT_CENTER = [52.0093828, 4.3580124];
  var OSM_TILES = "https://tile.openstreetmap.org/{z}/{x}/{y}.png";
  var OSM_ATTRIBUTION = '&copy; <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener">OpenStreetMap</a>-bijdragers';

  var KIND_LABELS = {
    member: "Lid",
    house: "Verenigingshuis",
    ambassador_house: "Ambassadeurshuis",
    sint_jansbrug: "Sociëteit"
  };

  var LINK_LABELS = {
    member: "Bekijk in de Webalmanak",
    house: "Bekijk de groep",
    ambassador_house: "Bekijk de groep",
    sint_jansbrug: "Meer over de sociëteit"
  };

  var Z_INDEX_OFFSET = {
    member: 100,
    house: 200,
    ambassador_house: 300,
    sint_jansbrug: 500
  };

  var CTRL_WHEEL_ZOOM_THRESHOLD = 50;

  var ICON_HTML = {
    member:
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 44" width="30" height="41" aria-hidden="true">' +
      '<path d="M16 1.5C8.55 1.5 2.5 7.55 2.5 15c0 9.8 13.5 27.5 13.5 27.5S29.5 24.8 29.5 15C29.5 7.55 23.45 1.5 16 1.5Z" fill="#dc2626" stroke="#ffffff" stroke-width="2.5"/>' +
      '<circle cx="16" cy="15" r="4.75" fill="#ffffff"/>' +
      "</svg>",
    house:
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40" width="38" height="38" aria-hidden="true">' +
      '<circle cx="20" cy="20" r="18" fill="#ffffff" stroke="#44403c" stroke-width="2.5"/>' +
      '<path d="M20 9.5 9.5 19h3v10h5.5v-5.5h4V29h5.5V19h3L20 9.5Z" fill="#44403c"/>' +
      "</svg>",
    ambassador_house:
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40" width="38" height="38" aria-hidden="true">' +
      '<circle cx="20" cy="20" r="18" fill="#fffbeb" stroke="#d97706" stroke-width="2.5"/>' +
      '<path d="M20 9.5 9.5 19h3v10h5.5v-5.5h4V29h5.5V19h3L20 9.5Z" fill="#d97706"/>' +
      "</svg>",
    sint_jansbrug:
      '<span class="woonkaart-sjb-logo"><img src="/static/img/sjb-kippebrug.svg" alt=""/></span>'
  };

  function createElement(tag, className, text) {
    var element = document.createElement(tag);
    if (className) {
      element.className = className;
    }
    if (text !== undefined) {
      element.textContent = text;
    }
    return element;
  }

  function residentsOf(point) {
    if (Array.isArray(point.residents) && point.residents.length) {
      return point.residents;
    }
    if (point.kind === "member" && point.name) {
      return [{ name: point.name, url: point.url }];
    }
    return [];
  }

  function createIcon(kind, residentCount) {
    var html = ICON_HTML[kind] || ICON_HTML.member;
    if (residentCount > 1) {
      html += '<span class="woonkaart-pin-badge">' + String(residentCount) + "</span>";
    }
    if (kind === "sint_jansbrug") {
      return window.L.divIcon({
        className: "woonkaart-div-icon",
        html: html,
        iconSize: [48, 48],
        iconAnchor: [24, 24],
        popupAnchor: [0, -24]
      });
    }
    if (kind === "house" || kind === "ambassador_house") {
      return window.L.divIcon({
        className: "woonkaart-div-icon",
        html: html,
        iconSize: [38, 38],
        iconAnchor: [19, 19],
        popupAnchor: [0, -20]
      });
    }
    return window.L.divIcon({
      className: "woonkaart-div-icon",
      html: html,
      iconSize: [30, 41],
      iconAnchor: [15, 41],
      popupAnchor: [0, -38]
    });
  }

  function appendResidentList(parent, residents) {
    var list = createElement("ul", "woonkaart-popup-residents");
    residents.forEach(function (resident) {
      var item = createElement("li");
      var label = resident.name || "Onbekend";
      if (resident.url) {
        var link = createElement("a", "woonkaart-popup-resident", label);
        link.href = resident.url;
        link.title = "Bekijk " + label + " in de Webalmanak";
        item.appendChild(link);
      } else {
        item.textContent = label;
      }
      list.appendChild(item);
    });
    parent.appendChild(list);
  }

  function appendMainLink(parent, kind, url) {
    if (!url) {
      return;
    }
    var link = createElement("a", "woonkaart-popup-link", LINK_LABELS[kind] || "Openen");
    link.href = url;
    parent.appendChild(link);
  }

  function buildPopup(point) {
    var wrapper = createElement("div", "woonkaart-popup");
    var residents = residentsOf(point);
    var isMemberPin = point.kind === "member";

    var kind = createElement(
      "span",
      "woonkaart-popup-kind",
      isMemberPin && residents.length > 1 ? "Bewoners" : KIND_LABELS[point.kind] || "Locatie"
    );
    wrapper.appendChild(kind);

    if (isMemberPin) {
      if (residents.length > 1) {
        appendResidentList(wrapper, residents);
        return wrapper;
      }
      var single = residents.length === 1 ? residents[0] : null;
      var name = createElement(
        "strong",
        "woonkaart-popup-name",
        (single && single.name) || point.name || "Onbekend"
      );
      wrapper.appendChild(name);
      appendMainLink(wrapper, point.kind, (single && single.url) || point.url);
      return wrapper;
    }

    wrapper.appendChild(createElement("strong", "woonkaart-popup-name", point.name || "Onbekend"));
    appendMainLink(wrapper, point.kind, point.url);

    if (residents.length) {
      var section = createElement("div", "woonkaart-popup-residents-section");
      section.appendChild(
        createElement(
          "span",
          "woonkaart-popup-residents-title",
          residents.length === 1 ? "Bewoner" : "Bewoners"
        )
      );
      appendResidentList(section, residents);
      wrapper.appendChild(section);
    }
    return wrapper;
  }

  function readPoints(container) {
    try {
      var raw = container.getAttribute("data-woonkaart-points") || "[]";
      var parsed = JSON.parse(raw);
      return Array.isArray(parsed) ? parsed : [];
    } catch (error) {
      return [];
    }
  }

  function residentNames(point) {
    return residentsOf(point)
      .map(function (resident) {
        return resident.name;
      })
      .filter(Boolean);
  }

  function tooltipText(point) {
    var names = residentNames(point);
    if (point.kind === "member") {
      return names.length ? names.join(", ") : point.name || "Locatie";
    }
    var label = point.name || "Locatie";
    if (names.length) {
      return label + " — " + names.join(", ");
    }
    return label;
  }

  function buildTooltip(point) {
    var names = residentNames(point);
    if (point.kind === "member" || !names.length) {
      return createElement("div", "woonkaart-tooltip", tooltipText(point));
    }
    var wrapper = createElement("div", "woonkaart-tooltip");
    wrapper.appendChild(createElement("strong", "woonkaart-tooltip-title", point.name || "Locatie"));
    wrapper.appendChild(createElement("span", "woonkaart-tooltip-residents", names.join(", ")));
    return wrapper;
  }

  function normalizeWheelDelta(event) {
    if (event.deltaMode === 1) {
      return event.deltaY * 40;
    }
    if (event.deltaMode === 2) {
      return event.deltaY * 400;
    }
    return event.deltaY;
  }

  // Keep normal wheel scrolling for the page and only zoom the map while
  // Ctrl is held down.
  function enableCtrlWheelZoom(map, container) {
    var accumulatedDelta = 0;

    container.addEventListener(
      "wheel",
      function (event) {
        if (!event.ctrlKey) {
          accumulatedDelta = 0;
          return;
        }

        event.preventDefault();
        accumulatedDelta += normalizeWheelDelta(event);
        if (Math.abs(accumulatedDelta) < CTRL_WHEEL_ZOOM_THRESHOLD) {
          return;
        }

        var direction = accumulatedDelta < 0 ? 1 : -1;
        accumulatedDelta = 0;
        var nextZoom = Math.max(map.getMinZoom(), Math.min(map.getMaxZoom(), map.getZoom() + direction));
        if (nextZoom !== map.getZoom()) {
          map.setZoom(nextZoom);
        }
      },
      { passive: false }
    );
  }

  function initWoonkaart() {
    var container = document.getElementById("woonkaart");
    if (!container || !window.L) {
      return;
    }

    var map = window.L.map(container, {
      center: DEFAULT_CENTER,
      zoom: 14,
      minZoom: 10,
      maxZoom: 19,
      scrollWheelZoom: false,
      keyboard: true
    });
    enableCtrlWheelZoom(map, container);

    window.L.tileLayer(OSM_TILES, {
      maxZoom: 19,
      attribution: OSM_ATTRIBUTION
    }).addTo(map);

    var points = readPoints(container);
    var bounds = window.L.latLngBounds([]);

    points.forEach(function (point) {
      var latitude = Number(point.lat);
      var longitude = Number(point.lng);
      if (!Number.isFinite(latitude) || !Number.isFinite(longitude)) {
        return;
      }
      if (latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180) {
        return;
      }

      var kind = point.kind || "member";
      var residents = residentsOf(point);
      var label = tooltipText(point);
      var marker = window.L.marker([latitude, longitude], {
        icon: createIcon(kind, residents.length),
        title: label,
        alt: label,
        keyboard: true,
        zIndexOffset: Z_INDEX_OFFSET[kind] || 0
      }).addTo(map);

      marker.bindPopup(buildPopup(point), { maxWidth: 280 });
      marker.bindTooltip(buildTooltip(point), {
        direction: "top",
        offset: [0, -6],
        opacity: 0.92
      });
      bounds.extend([latitude, longitude]);
    });

    if (bounds.isValid()) {
      if (bounds.getNorthEast().equals(bounds.getSouthWest())) {
        map.setView(bounds.getCenter(), 15);
      } else {
        map.fitBounds(bounds, { padding: [42, 42], maxZoom: 15 });
      }
    }

    window.setTimeout(function () {
      map.invalidateSize();
    }, 0);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", initWoonkaart);
  } else {
    initWoonkaart();
  }
})();
