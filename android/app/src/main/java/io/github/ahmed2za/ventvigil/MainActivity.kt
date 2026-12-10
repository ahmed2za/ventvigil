package io.github.ahmed2za.ventvigil

import android.Manifest
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import io.github.ahmed2za.ventvigil.device.Notifications
import io.github.ahmed2za.ventvigil.device.pushAvailable
import io.github.ahmed2za.ventvigil.ui.MainScreen
import io.github.ahmed2za.ventvigil.ui.MainViewModel
import io.github.ahmed2za.ventvigil.ui.VentVigilTheme
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {
    private val viewModel: MainViewModel by viewModels {
        viewModelFactory {
            initializer { MainViewModel((application as VentVigilApp).container.repository) }
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // The app is drawn on paper, so system icons stay dark in dark mode too.
        val transparent = android.graphics.Color.TRANSPARENT
        enableEdgeToEdge(
            SystemBarStyle.light(transparent, transparent),
            SystemBarStyle.light(transparent, transparent),
        )
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) { viewModel.stayConnected() }
        }
        lifecycleScope.launch {
            viewModel.state.map { it.signedIn }.distinctUntilChanged().collect { signedIn ->
                if (!signedIn) Notifications(this@MainActivity).clear()
            }
        }
        // Only on a fresh start, so turning the phone does not ask again.
        if (savedInstanceState == null) lifecycleScope.launch { askForNotifications() }
        setContent {
            VentVigilTheme { MainScreen(viewModel) }
        }
    }

    private suspend fun askForNotifications() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU || !pushAvailable(this)) return
        viewModel.state.first { it.signedIn }
        // Android shows nothing if the answer is already final.
        requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 0)
    }
}
