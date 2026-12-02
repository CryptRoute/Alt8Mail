try {
  if (localStorage.getItem("a8m_admin_theme") === "dark") {
    document.documentElement.dataset.theme = "dark";
  }
} catch (error) { /* private mode */ }
