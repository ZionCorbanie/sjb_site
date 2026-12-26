(function () {
  "use strict";

  function formatTime(seconds) {
    if (!isFinite(seconds) || seconds < 0) {
      return "0:00";
    }
    var minutes = Math.floor(seconds / 60);
    var remaining = Math.floor(seconds % 60);
    return minutes + ":" + (remaining < 10 ? "0" : "") + remaining;
  }

  function ready() {
    var audio = document.getElementById("music-player-audio");
    var bar = document.getElementById("music-player-bar");
    if (!audio || !bar) {
      return;
    }

    var titleEl = bar.querySelector("[data-player-title]");
    var subtitleEl = bar.querySelector("[data-player-subtitle]");
    var toggleBtn = bar.querySelector("[data-player-toggle]");
    var playIcon = toggleBtn.querySelector("[data-player-icon-play]");
    var pauseIcon = toggleBtn.querySelector("[data-player-icon-pause]");
    var prevBtn = bar.querySelector("[data-player-prev]");
    var nextBtn = bar.querySelector("[data-player-next]");
    var closeBtn = bar.querySelector("[data-player-close]");
    var seek = bar.querySelector("[data-player-seek]");
    var currentEl = bar.querySelector("[data-player-current]");
    var durationEl = bar.querySelector("[data-player-duration]");

    var queue = [];
    var index = -1;
    var currentURL = "";

    function trackData(row) {
      return {
        id: row.getAttribute("data-track-id") || "",
        name: row.getAttribute("data-track-name") || "",
        url: row.getAttribute("data-track-url") || "",
        album: row.getAttribute("data-track-album") || "",
        kind: row.getAttribute("data-track-kind") || ""
      };
    }

    function albumRows(album) {
      if (!album) {
        return [];
      }
      return Array.prototype.slice.call(album.querySelectorAll("[data-music-track]"));
    }

    function updateToggle(playing) {
      var label = playing ? "Pauzeren" : "Afspelen";
      if (playIcon) {
        playIcon.classList.toggle("hidden", playing);
      }
      if (pauseIcon) {
        pauseIcon.classList.toggle("hidden", !playing);
      }
      toggleBtn.setAttribute("aria-label", label);
      toggleBtn.setAttribute("title", label);
    }

    function markActiveRow() {
      document.querySelectorAll("[data-music-track]").forEach(function (row) {
        row.removeAttribute("data-active");
      });
      var track = queue[index];
      if (!track || !track.id) {
        return;
      }
      var active = document.querySelector('[data-music-track][data-track-id="' + track.id + '"]');
      if (active) {
        active.setAttribute("data-active", "true");
      }
    }

    function updateProgress() {
      var duration = isFinite(audio.duration) && audio.duration > 0 ? audio.duration : 0;
      var current = isFinite(audio.currentTime) && audio.currentTime > 0 ? audio.currentTime : 0;
      if (duration > 0) {
        current = Math.min(current, duration);
        seek.max = String(duration);
        seek.value = String(current);
      } else {
        seek.max = "0";
        seek.value = "0";
      }
      currentEl.textContent = formatTime(current);
      durationEl.textContent = formatTime(duration);
    }

    function updateTrackInfo() {
      var track = queue[index];
      if (!track) {
        titleEl.textContent = "";
        subtitleEl.textContent = "";
        return;
      }
      titleEl.textContent = track.name;
      var parts = [];
      if (track.album) {
        parts.push(track.album);
      }
      if (track.kind) {
        parts.push(track.kind);
      }
      if (queue.length > 1) {
        parts.push((index + 1) + " / " + queue.length);
      }
      subtitleEl.textContent = parts.join(" · ");
    }

    function loadTrack(autoplay) {
      if (index < 0 || index >= queue.length) {
        return;
      }
      var track = queue[index];
      currentURL = track.url;
      audio.src = track.url;
      audio.load();
      updateTrackInfo();
      updateToggle(false);
      currentEl.textContent = "0:00";
      durationEl.textContent = "0:00";
      seek.value = "0";
      bar.classList.remove("hidden");
      markActiveRow();
      if (autoplay) {
        var promise = audio.play();
        if (promise && typeof promise.catch === "function") {
          promise.catch(function () {});
        }
      }
    }

    function playRows(rows, startIndex) {
      if (!rows.length) {
        return;
      }
      queue = rows.map(trackData);
      index = Math.max(0, Math.min(startIndex, queue.length - 1));
      loadTrack(true);
    }

    function playAlbum(album) {
      playRows(albumRows(album), 0);
    }

    function playRow(row) {
      var album = row.closest("[data-music-album]");
      var rows = album ? albumRows(album) : [row];
      var track = trackData(row);
      if (currentURL && currentURL === track.url) {
        if (audio.paused) {
          var promise = audio.play();
          if (promise && typeof promise.catch === "function") {
            promise.catch(function () {});
          }
        } else {
          audio.pause();
        }
        return;
      }
      var startIndex = rows.indexOf(row);
      if (startIndex < 0) {
        rows = [row];
        startIndex = 0;
      }
      playRows(rows, startIndex);
    }

    function playNext(auto) {
      if (index + 1 < queue.length) {
        index++;
        loadTrack(true);
        return;
      }
      if (auto) {
        updateToggle(false);
      }
    }

    function playPrevious() {
      if (!queue.length) {
        return;
      }
      if (audio.currentTime > 3) {
        audio.currentTime = 0;
        return;
      }
      if (index > 0) {
        index--;
        loadTrack(true);
      } else {
        audio.currentTime = 0;
      }
    }

    document.addEventListener("click", function (event) {
      var target = event.target;
      if (!target || !target.closest) {
        return;
      }
      var playBtn = target.closest("[data-play-track]");
      if (playBtn) {
        event.preventDefault();
        var row = playBtn.closest("[data-music-track]");
        if (row) {
          playRow(row);
        }
        return;
      }
      var albumBtn = target.closest("[data-play-album]");
      if (albumBtn) {
        event.preventDefault();
        playAlbum(albumBtn.closest("[data-music-album]"));
      }
    });

    toggleBtn.addEventListener("click", function () {
      if (!currentURL) {
        return;
      }
      if (audio.paused) {
        var promise = audio.play();
        if (promise && typeof promise.catch === "function") {
          promise.catch(function () {});
        }
      } else {
        audio.pause();
      }
    });

    prevBtn.addEventListener("click", playPrevious);
    nextBtn.addEventListener("click", function () {
      playNext(false);
    });
    closeBtn.addEventListener("click", function () {
      audio.pause();
      audio.removeAttribute("src");
      audio.load();
      queue = [];
      index = -1;
      currentURL = "";
      bar.classList.add("hidden");
      markActiveRow();
      titleEl.textContent = "";
      subtitleEl.textContent = "";
      updateToggle(false);
    });

    seek.addEventListener("input", function () {
      if (!currentURL || !isFinite(audio.duration) || audio.duration <= 0) {
        return;
      }
      var value = parseFloat(seek.value);
      if (isFinite(value)) {
        audio.currentTime = Math.min(Math.max(value, 0), audio.duration);
        updateProgress();
      }
    });

    audio.addEventListener("play", function () {
      updateToggle(true);
    });
    audio.addEventListener("pause", function () {
      updateToggle(false);
    });
    audio.addEventListener("ended", function () {
      playNext(true);
    });
    audio.addEventListener("timeupdate", updateProgress);
    audio.addEventListener("loadedmetadata", updateProgress);
    audio.addEventListener("durationchange", updateProgress);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", ready);
  } else {
    ready();
  }
})();
