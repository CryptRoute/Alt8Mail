try {
  if (localStorage.getItem("a8m_admin_nav_collapsed") !== "false") {
    document.body.classList.add("nav-collapsed");
  }
} catch (error) { /* private mode */ }
