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

  function createIcon(kind, offset) {
    var dx = offset ? offset[0] : 0;
    var dy = offset ? offset[1] : 0;
    var html = ICON_HTML[kind] || ICON_HTML.member;
    if (kind === "sint_jansbrug") {
      return window.L.divIcon({
        className: "woonkaart-div-icon",
        html: html,
        iconSize: [48, 48],
        iconAnchor: [24 - dx, 24 - dy],
        popupAnchor: [dx, -24 + dy]
      });
    }
    if (kind === "house" || kind === "ambassador_house") {
      return window.L.divIcon({
        className: "woonkaart-div-icon",
        html: html,
        iconSize: [38, 38],
        iconAnchor: [19 - dx, 19 - dy],
        popupAnchor: [dx, -20 + dy]
      });
    }
    return window.L.divIcon({
      className: "woonkaart-div-icon",
      html: html,
      iconSize: [30, 41],
      iconAnchor: [15 - dx, 41 - dy],
      popupAnchor: [dx, -38 + dy]
    });
  }

  function buildPopup(point) {
    var wrapper = document.createElement("div");
    wrapper.className = "woonkaart-popup";

    var kind = document.createElement("span");
    kind.className = "woonkaart-popup-kind";
    kind.textContent = KIND_LABELS[point.kind] || "Locatie";
    wrapper.appendChild(kind);

    var name = document.createElement("strong");
    name.className = "woonkaart-popup-name";
    name.textContent = point.name || "Onbekend";
    wrapper.appendChild(name);

    if (point.url) {
      var link = document.createElement("a");
      link.className = "woonkaart-popup-link";
      link.href = point.url;
      link.textContent = LINK_LABELS[point.kind] || "Openen";
      wrapper.appendChild(link);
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

  // Members often live at the same address (and therefore share exact
  // coordinates). Fan out markers with identical coordinates so every pin
  // remains clickable; the Sint Jansbrug logo stays at the centre.
  function computeOffsets(points) {
    var groups = {};
    var byID = {};
    var offsets = {};

    points.forEach(function (point) {
      var latitude = Number(point.lat);
      var longitude = Number(point.lng);
      if (!Number.isFinite(latitude) || !Number.isFinite(longitude)) {
        return;
      }
      byID[point.id] = point;
      var key = latitude.toFixed(7) + "," + longitude.toFixed(7);
      if (!groups[key]) {
        groups[key] = [];
      }
      groups[key].push(point.id);
    });

    Object.keys(groups).forEach(function (key) {
      var ids = groups[key];
      if (ids.length < 2) {
        return;
      }
      var centreID = null;
      ids.forEach(function (id) {
        if (byID[id] && byID[id].kind === "sint_jansbrug") {
          centreID = id;
        }
      });
      var movable = ids.filter(function (id) {
        return id !== centreID;
      });
      if (centreID) {
        offsets[centreID] = [0, 0];
      }
      if (movable.length === 1) {
        if (centreID) {
          offsets[movable[0]] = [24, 0];
        }
        return;
      }
      var radius = Math.min(44, 16 + movable.length * 4);
      movable.forEach(function (id, index) {
        var angle = (2 * Math.PI * index) / movable.length - Math.PI / 2;
        offsets[id] = [Math.round(Math.cos(angle) * radius), Math.round(Math.sin(angle) * radius)];
      });
    });
    return offsets;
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
    var offsets = computeOffsets(points);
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
      var offset = offsets[point.id] || [0, 0];
      var marker = window.L.marker([latitude, longitude], {
        icon: createIcon(kind, offset),
        title: point.name || "Locatie",
        alt: point.name || "Locatie",
        keyboard: true,
        zIndexOffset: Z_INDEX_OFFSET[kind] || 0
      }).addTo(map);

      marker.bindPopup(buildPopup(point), { maxWidth: 260 });
      marker.bindTooltip(point.name || "Locatie", {
        direction: "top",
        offset: [offset[0], -6 + offset[1]],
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
