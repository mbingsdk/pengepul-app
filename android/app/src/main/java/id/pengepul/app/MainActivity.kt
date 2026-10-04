package id.pengepul.app

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import id.pengepul.app.ui.PengepulApp
import id.pengepul.app.ui.PengepulTheme

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val container = (application as PengepulApplication).container
        setContent { PengepulTheme { PengepulApp(container) } }
    }
}
