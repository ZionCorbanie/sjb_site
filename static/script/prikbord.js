(function () {
  "use strict";

  function initPromoCarousel(carousel) {
    if (!carousel || carousel.getAttribute("data-promo-initialized") === "true") {
      return;
    }
    var track = carousel.querySelector("[data-promo-track]");
    if (!track) {
      return;
    }
    carousel.setAttribute("data-promo-initialized", "true");

    var slides = Array.prototype.slice.call(track.querySelectorAll("[data-promo-slide]"));
    var prevBtn = carousel.querySelector("[data-promo-prev]");
    var nextBtn = carousel.querySelector("[data-promo-next]");
    var counter = carousel.querySelector("[data-promo-counter]");
    var currentIndex = 0;
    var autoAdvanceDelay = 5000;
    var pauseUntil = 0;
    var pointerInside = false;
    var focusInside = false;
    var reducedMotion = Boolean(
      window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches
    );

    function setCounter(index) {
      currentIndex = index;
      if (counter) {
        counter.textContent = (index + 1) + " / " + slides.length;
      }
    }

    function indexFromScroll() {
      var width = track.clientWidth || 1;
      return Math.max(0, Math.min(slides.length - 1, Math.round(track.scrollLeft / width)));
    }

    function goTo(index) {
      if (!slides.length) {
        return;
      }
      var target = ((index % slides.length) + slides.length) % slides.length;
      setCounter(target);
      track.scrollTo({
        left: target * track.clientWidth,
        behavior: "smooth"
      });
    }

    function pauseBriefly() {
      pauseUntil = Date.now() + autoAdvanceDelay;
    }

    function canAutoAdvance() {
      if (slides.length <= 1 || reducedMotion) {
        return false;
      }
      if (document.hidden || pointerInside || focusInside) {
        return false;
      }
      return Date.now() >= pauseUntil;
    }

    if (prevBtn) {
      prevBtn.addEventListener("click", function () {
        pauseBriefly();
        goTo(currentIndex - 1);
      });
    }
    if (nextBtn) {
      nextBtn.addEventListener("click", function () {
        pauseBriefly();
        goTo(currentIndex + 1);
      });
    }

    var scrollTimeout;
    track.addEventListener(
      "scroll",
      function () {
        window.clearTimeout(scrollTimeout);
        scrollTimeout = window.setTimeout(function () {
          setCounter(indexFromScroll());
        }, 80);
      },
      { passive: true }
    );

    track.addEventListener("keydown", function (event) {
      if (event.key === "ArrowLeft") {
        event.preventDefault();
        pauseBriefly();
        goTo(currentIndex - 1);
      } else if (event.key === "ArrowRight") {
        event.preventDefault();
        pauseBriefly();
        goTo(currentIndex + 1);
      }
    });

    track.addEventListener("pointerdown", pauseBriefly);
    track.addEventListener("touchstart", pauseBriefly, { passive: true });
    track.addEventListener("wheel", pauseBriefly, { passive: true });

    carousel.addEventListener("mouseenter", function () {
      pointerInside = true;
    });
    carousel.addEventListener("mouseleave", function () {
      pointerInside = false;
    });
    carousel.addEventListener("focusin", function () {
      focusInside = true;
    });
    carousel.addEventListener("focusout", function (event) {
      if (!carousel.contains(event.relatedTarget)) {
        focusInside = false;
      }
    });

    window.addEventListener("resize", function () {
      track.scrollLeft = currentIndex * track.clientWidth;
    });

    setCounter(0);

    if (slides.length > 1 && !reducedMotion) {
      var autoTimer = window.setInterval(function () {
        if (!carousel.isConnected) {
          window.clearInterval(autoTimer);
          return;
        }
        if (!canAutoAdvance()) {
          return;
        }
        goTo(currentIndex + 1);
      }, autoAdvanceDelay);
    }
  }

  function initPromoCarousels() {
    var carousels = document.querySelectorAll("[data-promo-carousel]");
    Array.prototype.forEach.call(carousels, initPromoCarousel);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", initPromoCarousels);
  } else {
    initPromoCarousels();
  }

  document.addEventListener("htmx:afterSwap", initPromoCarousels);
})();
