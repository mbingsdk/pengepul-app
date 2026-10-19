package id.lame.app.owner

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

data class DailyUiState(val date:String,val busy:Boolean=false,val view:DailyView=DailyView(),val closing:Boolean=false)
class DailyViewModel(private val repo:DailyRepository,val identity:OwnerIdentity,private val saved:SavedStateHandle=SavedStateHandle()):ViewModel(){
    private val mutable=MutableStateFlow(DailyUiState(saved["date"] ?: SimpleDateFormat("yyyy-MM-dd",Locale.ROOT).format(Date())))
    val state=mutable.asStateFlow()
    private var request:Job?=null
    private var binding:String?=null
    private var generation=0
    init {
        viewModelScope.launch {repo.watchAccess(identity).collect { next ->
            binding=next
            val old=mutable.value.view
            if(old.report!=null && old.binding!=next)mutable.update {it.copy(view=DailyView(problem="ACCESS_REQUIRED"),closing=false)}
        }}
    }
    fun date(value:String){generation++;request?.cancel();saved["date"]=value;mutable.value=DailyUiState(value)}
    fun refresh(){
        if(request?.isActive==true)return
        val date=mutable.value.date;val g=generation
        mutable.update {it.copy(busy=true,view=DailyView(),closing=false)}
        request=viewModelScope.launch {
            try {val v=repo.read(identity,date);if(g==generation)mutable.update {it.copy(view=if(v.report!=null && v.binding!=binding)DailyView(problem="ACCESS_REQUIRED") else v)}}
            finally {if(g==generation)mutable.update {it.copy(busy=false)}}
        }
    }
    fun closing(){if(mutable.value.view.report!=null)mutable.update {it.copy(closing=!it.closing)}}
    fun canOpen(section:String,row:OwnerRow):Boolean {
        val report=mutable.value.view.report ?: return false
        return report.sections[section]?.status=="AVAILABLE" &&
            (report.sections[section]!!.events.any {it.reference==row} || report.attention.any {it==row})
    }
}
