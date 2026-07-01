# 1) Define pricing as code. `moneta apply` syncs it to Stripe; `moneta compile`
#    emits planfile.lock.json that the SDK's check() reads.

feature "csvExport" { type = "boolean" }

feature "seats" { type = "seat" }

product "free" {
  name       = "Free"
  managed_by = "self"
  entitlements = {
    csvExport = false
    seats     = 1
  }
  price "monthly" {
    amount    = 0
    currency  = "usd"
    recurring = { interval = "month" }
  }
}

product "pro" {
  name       = "Pro"
  managed_by = "self"
  entitlements = {
    csvExport = true
    seats     = { included = 5, overage = 800 }
  }
  price "monthly" {
    amount    = 2000
    currency  = "usd"
    recurring = { interval = "month" }
  }
  price "annual" {
    amount    = 20000
    currency  = "usd"
    recurring = { interval = "year" }
  }
}

routing { usd = "stripe" }

provider "stripe" {
  mode = "test"
}
