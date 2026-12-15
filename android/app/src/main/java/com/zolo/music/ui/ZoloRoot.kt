package com.zolo.music.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import com.zolo.music.R
import com.zolo.music.data.SessionState
import com.zolo.music.data.SessionUser
import com.zolo.music.ui.theme.ZoloTheme
import com.zolo.music.ui.viewmodel.AuthViewModel
import com.zolo.music.ui.viewmodel.PlayerViewModel

@Composable
fun ZoloRoot(authViewModel: AuthViewModel = hiltViewModel()) {
    val state by authViewModel.state.collectAsStateWithLifecycle()

    ZoloTheme {
        Surface(
            modifier = Modifier.fillMaxSize(),
            color = MaterialTheme.colorScheme.background,
        ) {
            when (val current = state) {
                SessionState.Loading -> SplashScreen()
                SessionState.LoggedOut -> LoginScreen()
                is SessionState.LoggedIn -> MainNavigation(
                    user = current.user,
                    onLogout = authViewModel::logout,
                )
            }
        }
    }
}

@Composable
private fun SplashScreen() {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Image(
                painter = painterResource(R.drawable.zolo_logo),
                contentDescription = "Zolo",
                modifier = Modifier.height(72.dp),
                contentScale = ContentScale.Fit,
            )
            Spacer(Modifier.height(24.dp))
            CircularProgressIndicator(color = MaterialTheme.colorScheme.primary)
        }
    }
}

@Composable
private fun MainNavigation(
    user: SessionUser,
    onLogout: () -> Unit,
    playerViewModel: PlayerViewModel = hiltViewModel(),
) {
    val navController = rememberNavController()
    val backStackEntry by navController.currentBackStackEntryAsState()
    val route = backStackEntry?.destination?.route
    val playback by playerViewModel.state.collectAsStateWithLifecycle()

    Column(Modifier.fillMaxSize().navigationBarsPadding()) {
        NavHost(
            navController = navController,
            startDestination = "library",
            modifier = Modifier.weight(1f),
        ) {
            composable("library") {
                LibraryScreen(
                    user = user,
                    onLogout = onLogout,
                    onSearch = { navController.navigate("search") },
                    onArtistClick = { navController.navigate("artist/$it") },
                    onReleaseClick = { navController.navigate("release/$it") },
                    onPlaylistClick = { navController.navigate("playlist/$it") },
                )
            }
            composable("search") {
                SearchScreen(
                    onBack = { navController.popBackStack() },
                    onArtistClick = { navController.navigate("artist/$it") },
                    onReleaseClick = { navController.navigate("release/$it") },
                )
            }
            composable("artist/{artistId}") {
                ArtistScreen(
                    onBack = { navController.popBackStack() },
                    onReleaseClick = { navController.navigate("release/$it") },
                )
            }
            composable("release/{releaseId}") {
                ReleaseScreen(
                    onBack = { navController.popBackStack() },
                    onArtistClick = { navController.navigate("artist/$it") },
                )
            }
            composable("player") {
                PlayerScreen(
                    onBack = { navController.popBackStack() },
                    onOpenQueue = { navController.navigate("queue") },
                    viewModel = playerViewModel,
                )
            }
            composable("queue") {
                QueueScreen(onBack = { navController.popBackStack() })
            }
            composable("playlist/{playlistId}") {
                PlaylistScreen(onBack = { navController.popBackStack() })
            }
        }

        if (route != "player" && route != "queue" && playback.title != null) {
            MiniPlayer(
                state = playback,
                onOpen = { navController.navigate("player") },
                onToggle = playerViewModel::toggle,
            )
        }
    }
}
