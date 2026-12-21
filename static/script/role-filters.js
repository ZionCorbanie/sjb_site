(function () {
  "use strict";

  function normalize(value) {
    return String(value || "").toLowerCase().trim();
  }

  var groupSearch = document.getElementById("role-group-search");
  var groupTypeFilter = document.getElementById("role-group-type-filter");
  var groupList = document.getElementById("role-group-list");
  if (groupSearch && groupTypeFilter && groupList) {
    var groupOptions = Array.prototype.slice.call(groupList.querySelectorAll(".role-group-option"));
    var groupEmpty = document.getElementById("role-group-empty");
    var filterGroups = function () {
      var query = normalize(groupSearch.value);
      var type = groupTypeFilter.value;
      var visibleCount = 0;
      groupOptions.forEach(function (option) {
        var name = normalize(option.getAttribute("data-group-name"));
        var optionType = option.getAttribute("data-group-type") || "";
        var matches = (query === "" || name.indexOf(query) !== -1) && (type === "" || optionType === type);
        option.classList.toggle("hidden", !matches);
        if (matches) {
          visibleCount++;
        }
      });
      if (groupEmpty) {
        groupEmpty.classList.toggle("hidden", visibleCount > 0);
      }
    };
    groupSearch.addEventListener("input", filterGroups);
    groupTypeFilter.addEventListener("change", filterGroups);
    filterGroups();
  }

  var userSearch = document.getElementById("role-user-search");
  var userList = document.getElementById("role-user-list");
  if (userSearch && userList) {
    var userOptions = Array.prototype.slice.call(userList.querySelectorAll(".role-user-option"));
    var userEmpty = document.getElementById("role-user-empty");
    var filterUsers = function () {
      var query = normalize(userSearch.value);
      var visibleCount = 0;
      userOptions.forEach(function (option) {
        var name = normalize(option.getAttribute("data-user-name"));
        var matches = query === "" || name.indexOf(query) !== -1;
        option.classList.toggle("hidden", !matches);
        if (matches) {
          visibleCount++;
        }
      });
      if (userEmpty) {
        userEmpty.classList.toggle("hidden", visibleCount > 0);
      }
    };
    userSearch.addEventListener("input", filterUsers);
    filterUsers();
  }
})();
