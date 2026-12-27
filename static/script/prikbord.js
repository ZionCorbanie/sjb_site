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

    if (prevBtn) {
      prevBtn.addEventListener("click", function () {
        goTo(currentIndex - 1);
      });
    }
    if (nextBtn) {
      nextBtn.addEventListener("click", function () {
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
        goTo(currentIndex - 1);
      } else if (event.key === "ArrowRight") {
        event.preventDefault();
        goTo(currentIndex + 1);
      }
    });

    window.addEventListener("resize", function () {
      track.scrollLeft = currentIndex * track.clientWidth;
    });

    setCounter(0);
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
