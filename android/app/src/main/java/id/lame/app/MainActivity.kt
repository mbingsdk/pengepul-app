package id.lame.app

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.SystemBarStyle
import id.lame.app.ui.LameApp
import id.lame.app.ui.designsystem.LameTheme

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.light(android.graphics.Color.TRANSPARENT, getColor(R.color.lame_canvas)),
            navigationBarStyle = SystemBarStyle.light(android.graphics.Color.TRANSPARENT, getColor(R.color.lame_text_primary)),
        )
        val container = (application as LameApplication).container
        setContent { LameTheme { LameApp(container) } }
    }
}
