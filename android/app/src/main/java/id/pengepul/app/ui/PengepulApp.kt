package id.pengepul.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import id.pengepul.app.R
import id.pengepul.app.core.AppContainer

@Composable
fun PengepulApp(container: AppContainer) {
    val viewModel: FoundationViewModel = viewModel(factory = viewModelFactory {
        initializer { FoundationViewModel(container.installationRepository) }
    })
    val state by viewModel.state.collectAsStateWithLifecycle()
    val navController = rememberNavController()
    Scaffold { insets ->
        NavHost(navController, startDestination = "home", modifier = Modifier.padding(insets)) {
            composable("home") {
                Column(Modifier.fillMaxSize().padding(Spacing.large), verticalArrangement = Arrangement.spacedBy(Spacing.medium)) {
                    Text(stringResource(R.string.app_name), style = MaterialTheme.typography.headlineMedium)
                    Text(stringResource(R.string.welcome), style = MaterialTheme.typography.titleLarge)
                    Text(stringResource(R.string.foundation_message))
                    TextButton(onClick = { navController.navigate("about") }, enabled = state.initialized) {
                        Text(stringResource(R.string.about))
                    }
                }
            }
            composable("about") {
                Column(Modifier.fillMaxSize().padding(Spacing.large), verticalArrangement = Arrangement.spacedBy(Spacing.medium)) {
                    Text(stringResource(R.string.about), style = MaterialTheme.typography.headlineMedium)
                    Text(stringResource(R.string.about_message))
                    TextButton(onClick = { navController.popBackStack() }) { Text(stringResource(R.string.back)) }
                }
            }
        }
    }
}
