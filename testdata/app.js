// Minified-ish front-end bundle for the Acme dashboard.
const API = "/api/v1";

async function loadUser(id) {
  return fetch("/api/v1/getUserProfile?userId=" + id);
}

axios.get("/api/v1/listInvoices?page=1&limit=25&sort=date");
axios.post("/api/v1/updateUserProfile", { userId: 1, displayName: "x" });

const routes = {
  invoices: "/api/v1/listInvoices",
  invoiceDetail: "/api/v1/getInvoice",
  customers: "/api/v1/listCustomers",
  exportData: "/api/v1/exportInvoices?format=csv",
};

// A newer endpoint slipped into v2 but never linked anywhere visible.
fetch("/api/v2/getUserProfile");
