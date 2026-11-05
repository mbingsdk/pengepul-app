package id.lame.app.auth

import id.lame.app.core.AppContainer
import id.lame.app.finance.sync.HttpFinanceTransport
import id.lame.app.inventory.sync.HttpInventoryTransport
import id.lame.app.sales.sync.HttpSalesTransport

/** Calls the same independent module capabilities/enrollment paths as pilot setup.
 * Existing local actor/device identity must match before any credential is saved. */
suspend fun AppContainer.prepareAccountAccess(member:AuthMembership,account:String) {
    val grants=authRepository.access(member.businessId,account)
    if(grants.isEmpty())throw AuthFault("MODULE_ACCESS_REQUIRED")
    for(g in grants) {
        if(member.role=="FIELD_WORKER"&&g.module!="FIELD")throw AuthFault("ACCESS_REQUIRED")
        when(g.module) {
            "FIELD" -> {
                val w=weighingApi.bootstrap("Bearer ${g.token}")
                if(w.businessId!=member.businessId||w.userId!=account||w.deviceId!=g.deviceId)throw AuthFault("IDENTITY_MISMATCH")
                val old=database.weighingDao().workspace()
                if(old!=null&&old!=w)throw AuthFault("DEVICE_NOT_OWNER")
                weighingRepository.enroll(w);deviceCredentials.save(g.token);weighingWork.enqueue()
            }
            "PURCHASE" -> {
                val c=purchaseApi.capabilities("Bearer ${g.token}")
                if(c.businessId!=member.businessId||c.userId!=account||c.deviceId!=g.deviceId)throw AuthFault("IDENTITY_MISMATCH")
                enrollPurchase(g.token)
            }
            "FINANCE" -> {
                val a=HttpFinanceTransport(financeApi){"Bearer ${g.token}"}.capabilities("").capabilities.access
                if(a.businessId!=member.businessId||a.userId!=account||a.deviceId!=g.deviceId)throw AuthFault("IDENTITY_MISMATCH")
                enrollFinance(g.token)
            }
            "INVENTORY" -> {
                val a=HttpInventoryTransport(inventoryApi){"Bearer ${g.token}"}.capabilities("").capabilities.access
                if(a.businessId!=member.businessId||a.userId!=account||a.deviceId!=g.deviceId)throw AuthFault("IDENTITY_MISMATCH")
                enrollInventory(g.token)
            }
            "SALES" -> {
                val a=HttpSalesTransport(salesApi){"Bearer ${g.token}"}.capabilities("").capabilities.access
                if(a.businessId!=member.businessId||a.userId!=account||a.deviceId!=g.deviceId)throw AuthFault("IDENTITY_MISMATCH")
                enrollSales(g.token)
            }
            else -> throw AuthFault("ACCESS_REQUIRED")
        }
    }
}
